package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/chkeeper/chkeeper/internal/chclient"
	"github.com/chkeeper/chkeeper/internal/model"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
	"github.com/chkeeper/chkeeper/internal/service"
	"github.com/gin-gonic/gin"
)

// ========== 数据均衡 ==========

func detectSkew(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no available nodes"})
		return
	}

	ch := clients[0]

	// 获取分片间数据分布
	distribution, err := ch.GetPartsDistribution()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 分析偏斜：计算每个分片的总数据量和行数
	shardBytes := make(map[float64]float64)
	shardRows := make(map[float64]float64)
	for _, row := range distribution {
		shardNum, _ := row["shard_num"].(float64)
		bytesOnDisk, _ := row["bytes_on_disk"].(float64)
		totalRows, _ := row["total_rows"].(float64)
		shardBytes[shardNum] += bytesOnDisk
		shardRows[shardNum] += totalRows
	}

	// 计算平均值和最大偏斜率
	var totalBytes float64
	var totalRows float64
	for _, b := range shardBytes { totalBytes += b }
	for _, r := range shardRows { totalRows += r }
	avgBytes := totalBytes / float64(len(shardBytes))
	avgRows := totalRows / float64(len(shardRows))

	// 生成偏斜报告
	var shardResults []map[string]interface{}
	for shard, bytes := range shardBytes {
		rows := shardRows[shard]
		byteSkew := (bytes - avgBytes) / avgBytes * 100
		rowSkew := (rows - avgRows) / avgRows * 100
		severity := "low"
		if byteSkew > 50 || byteSkew < -50 { severity = "high" }
		if byteSkew > 30 || byteSkew < -30 { severity = "medium" }
		shardResults = append(shardResults, map[string]interface{}{
			"shard_num":    shard,
			"total_bytes":  bytes,
			"total_rows":   rows,
			"byte_skew_pct": byteSkew,
			"row_skew_pct":  rowSkew,
			"severity":     severity,
		})
	}

	// 获取磁盘偏斜
	diskInfo, err := ch.GetDiskInfo()
	diskResults := []map[string]interface{}{}
	if err == nil {
		for _, d := range diskInfo {
			freeSpace, _ := d["free_space"].(float64)
			totalSpace, _ := d["total_space"].(float64)
			usage := (totalSpace - freeSpace) / totalSpace * 100
			diskResults = append(diskResults, map[string]interface{}{
				"name":        d["name"],
				"path":        d["path"],
				"usage_pct":   usage,
				"free":        d["free"],
				"total":       d["total"],
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"cluster_id":   id,
		"detected_at":  time.Now(),
		"shard_count":  len(shardBytes),
		"shards":       shardResults,
		"disks":        diskResults,
		"avg_bytes":    avgBytes,
		"avg_rows":     avgRows,
	}})
}

func getSkewReport(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no available nodes"})
		return
	}

	ch := clients[0]

	// 分片分布
	distribution, err := ch.GetPartsDistribution()
	var shards []map[string]interface{}
	if err == nil {
		shardBytes := make(map[float64]float64)
		for _, row := range distribution {
			shardNum, _ := row["shard_num"].(float64)
			bytesOnDisk, _ := row["bytes_on_disk"].(float64)
			shardBytes[shardNum] += bytesOnDisk
		}
		var total float64
		for _, b := range shardBytes { total += b }
		avg := total / float64(len(shardBytes))
		for shard, bytes := range shardBytes {
			shards = append(shards, map[string]interface{}{
				"shard_num":    shard,
				"bytes_on_disk": bytes,
				"skew_pct":     (bytes - avg) / avg * 100,
			})
		}
	}

	// 磁盘使用
	disks := []map[string]interface{}{}
	diskInfo, err := ch.GetDiskInfo()
	if err == nil {
		for _, d := range diskInfo {
			freeSpace, _ := d["free_space"].(float64)
			totalSpace, _ := d["total_space"].(float64)
			disks = append(disks, map[string]interface{}{
				"name":      d["name"],
				"path":      d["path"],
				"free":      d["free"],
				"total":     d["total"],
				"usage_pct": (totalSpace - freeSpace) / totalSpace * 100,
			})
		}
	}

	// 副本状态
	replicas, _ := ch.GetReplicaStatus()

	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"cluster_id":   id,
		"shards":       shards,
		"disks":        disks,
		"replicas":     replicas,
		"suggestions":  generateSkewSuggestions(shards, disks),
	}})
}

func createRebalanceTask(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		Type       string `json:"type"` // shard_rebalance/disk_rebalance/replica_fix/tiered_storage
		Source     string `json:"source"`
		Target     string `json:"target"`
		Partitions string `json:"partitions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	config, _ := json.Marshal(map[string]interface{}{
		"type":       req.Type,
		"source":     req.Source,
		"target":     req.Target,
		"partitions": req.Partitions,
	})

	task := &model.RebalanceTask{
		ClusterID: uint(id),
		Type:      req.Type,
		Status:    "planned",
		Config:    string(config),
	}
	sqlite.DB.Create(task)
	c.JSON(http.StatusCreated, gin.H{"data": task})
}

func listRebalanceTasks(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var tasks []model.RebalanceTask
	sqlite.DB.Where("cluster_id = ?", id).Find(&tasks)
	c.JSON(http.StatusOK, gin.H{"data": tasks})
}

func getRebalanceTask(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	tid, _ := strconv.Atoi(c.Param("tid"))
	var task model.RebalanceTask
	if err := sqlite.DB.Where("cluster_id = ? AND id = ?", id, tid).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": task})
}

// ========== 资源隔离 ==========

func getWorkloadTree(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var workloads []model.WorkloadConfig
	sqlite.DB.Where("cluster_id = ?", id).Find(&workloads)
	c.JSON(http.StatusOK, gin.H{"data": workloads})
}

func createWorkload(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		ResourceName   string `json:"resource_name"`
		WorkloadName   string `json:"workload_name"`
		ParentWorkload string `json:"parent_workload"`
		Weight         int    `json:"weight"`
		Priority       int    `json:"priority"`
		MaxConcurrency int    `json:"max_concurrency"`
		BoundUsers     string `json:"bound_users"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 同步到 ClickHouse (v23.11+)
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err == nil {
		clients := chclient.ParseHosts(cluster.Hosts)
		if len(clients) > 0 {
			ch := clients[0]
			ver, verErr := ch.GetVersion()
			if verErr == nil && strings.Compare(ver, "23.11") >= 0 {
				if req.ResourceName != "" {
					ch.ExecuteDDL(fmt.Sprintf("CREATE RESOURCE IF NOT EXISTS %s (READ ANY DISK, WRITE ANY DISK)", req.ResourceName))
				}
				sql := fmt.Sprintf("CREATE WORKLOAD IF NOT EXISTS %s", req.WorkloadName)
				if req.ParentWorkload != "" {
					sql += fmt.Sprintf(" IN %s", req.ParentWorkload)
				}
				sql += fmt.Sprintf(" SETTINGS weight=%d, priority=%d, max_concurrency=%d",
					req.Weight, req.Priority, req.MaxConcurrency)
				ch.ExecuteDDL(sql)

				if req.BoundUsers != "" {
					for _, u := range strings.Split(req.BoundUsers, ",") {
						u = strings.TrimSpace(u)
						if u != "" {
							ch.ExecuteDDL(fmt.Sprintf("ALTER USER %s SETTINGS workload = '%s'", u, req.WorkloadName))
						}
					}
				}
			}
		}
	}

	config, _ := json.Marshal(map[string]interface{}{
		"weight":          req.Weight,
		"priority":        req.Priority,
		"max_concurrency": req.MaxConcurrency,
	})

	wl := &model.WorkloadConfig{
		ClusterID:      uint(id),
		ResourceName:   req.ResourceName,
		WorkloadName:   req.WorkloadName,
		ParentWorkload: req.ParentWorkload,
		Config:         string(config),
		BoundUsers:     req.BoundUsers,
	}
	sqlite.DB.Create(wl)
	c.JSON(http.StatusCreated, gin.H{"data": wl})
}

func updateWorkload(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	wid, _ := strconv.Atoi(c.Param("wid"))
	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var wl model.WorkloadConfig
	if err := sqlite.DB.Where("id = ? AND cluster_id = ?", wid, id).First(&wl).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "workload not found"})
		return
	}

	cluster, err := clusterSvc.GetCluster(uint(id))
	if err == nil {
		clients := chclient.ParseHosts(cluster.Hosts)
		if len(clients) > 0 {
			ch := clients[0]
			for key, val := range req {
				ch.ExecuteDDL(fmt.Sprintf("ALTER WORKLOAD %s MODIFY SETTING %s = %v", wl.WorkloadName, key, val))
			}
		}
	}

	sqlite.DB.Model(&model.WorkloadConfig{}).Where("id = ?", wid).Updates(req)
	c.JSON(http.StatusOK, gin.H{"message": "updated"})
}

func deleteWorkload(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	wid, _ := strconv.Atoi(c.Param("wid"))

	var wl model.WorkloadConfig
	if err := sqlite.DB.Where("id = ? AND cluster_id = ?", wid, id).First(&wl).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "workload not found"})
		return
	}

	cluster, err := clusterSvc.GetCluster(uint(id))
	if err == nil {
		clients := chclient.ParseHosts(cluster.Hosts)
		if len(clients) > 0 {
			clients[0].ExecuteDDL(fmt.Sprintf("DROP WORKLOAD IF EXISTS %s", wl.WorkloadName))
		}
	}

	sqlite.DB.Delete(&model.WorkloadConfig{}, wid)
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// ========== 备份 ==========

func createBackup(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		Tables   string `json:"tables"`
		FilePath string `json:"file_path"` // clickhouse-backup config path
	}
	c.ShouldBindJSON(&req)

	backupName := "backup_" + time.Now().Format("20060102_150405")

	// 尝试调用 clickhouse-backup
	var backupOutput string
	if req.FilePath != "" {
		tablesArg := req.Tables
		if tablesArg == "" {
			tablesArg = "*"
		}
		output, err := chclient.RunBackup(req.FilePath, "create", "--tables", tablesArg)
		if err != nil {
			backupOutput = fmt.Sprintf("backup command failed: %v\n%s", err, output)
		} else {
			backupOutput = output
		}
	}

	backup := &model.Backup{
		ClusterID:   uint(id),
		BackupName:  backupName,
		Type:        "manual",
		Status:      "running",
		Tables:      req.Tables,
		StartedAt:   time.Now(),
	}
	sqlite.DB.Create(backup)

	c.JSON(http.StatusCreated, gin.H{
		"data":   backup,
		"output": backupOutput,
	})
}

func listBackups(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var backups []model.Backup
	sqlite.DB.Where("cluster_id = ?", id).Order("started_at DESC").Find(&backups)
	c.JSON(http.StatusOK, gin.H{"data": backups})
}

func restoreBackup(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	bid, _ := strconv.Atoi(c.Param("bid"))
	var backup model.Backup
	if err := sqlite.DB.Where("id = ? AND cluster_id = ?", bid, id).First(&backup).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "backup not found"})
		return
	}
	if backup.Status != "completed" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only completed backups can be restored"})
		return
	}

	// 标记为恢复中
	now := time.Now()
	sqlite.DB.Model(&backup).Updates(map[string]interface{}{
		"status":       "restoring",
		"completed_at": &now,
	})

	// 记录审计日志
	sqlite.DB.Create(&model.AuditLog{
		ClusterID: uint(id),
		Operator:  "system",
		Action:    "restore_backup",
		Target:    backup.BackupName,
		Detail:    fmt.Sprintf(`{"backup_id":%d,"tables":"%s"}`, bid, backup.Tables),
		Result:    "initiated",
		CreatedAt: time.Now(),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "restore initiated - use clickhouse-backup CLI to complete the operation",
		"backup":  backup,
	})
}

func deleteBackup(c *gin.Context) {
	bid, _ := strconv.Atoi(c.Param("bid"))
	sqlite.DB.Delete(&model.Backup{}, bid)
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// ========== 告警 ==========

func listAlertRules(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var rules []model.AlertRule
	sqlite.DB.Where("cluster_id = ?", id).Find(&rules)
	c.JSON(http.StatusOK, gin.H{"data": rules})
}

func createAlertRule(c *gin.Context) {
	var rule model.AlertRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 从路径参数设置 cluster_id
	if id, err := strconv.Atoi(c.Param("id")); err == nil {
		rule.ClusterID = uint(id)
	}
	sqlite.DB.Create(&rule)
	c.JSON(http.StatusCreated, gin.H{"data": rule})
}

func listAlertEvents(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var events []model.AlertEvent
	sqlite.DB.Where("cluster_id = ?", id).Order("fired_at DESC").Limit(50).Find(&events)
	c.JSON(http.StatusOK, gin.H{"data": events})
}

// testAlertNotify 测试告警通知
func testAlertNotify(c *gin.Context) {
	var req struct {
		Channel  string `json:"channel"`  // feishu/dingtalk/wecom
		Webhook  string `json:"webhook"`
		Title    string `json:"title"`
		Message  string `json:"message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	alertSvc := service.NewAlertService()
	switch req.Channel {
	case "feishu":
		alertSvc.AddNotifier("feishu", &service.FeishuNotifier{WebhookURL: req.Webhook})
	case "dingtalk":
		alertSvc.AddNotifier("dingtalk", &service.DingTalkNotifier{WebhookURL: req.Webhook})
	case "wecom":
		alertSvc.AddNotifier("wecom", &service.WeComNotifier{WebhookURL: req.Webhook})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unknown channel: " + req.Channel})
		return
	}

	title := req.Title
	if title == "" {
		title = "CHKeeper 测试告警"
	}
	message := req.Message
	if message == "" {
		message = "这是一条测试消息，来自 CHKeeper ClickHouse 集群管理平台。"
	}

	results := alertSvc.NotifyAll(title, message)
	c.JSON(http.StatusOK, gin.H{"data": results})
}

// ========== 配置 ==========

func getConfig(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no nodes"})
		return
	}
	settings, err := clients[0].Query("SELECT name, value, changed, description FROM system.settings ORDER BY name")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": settings})
}

func updateConfig(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no available nodes"})
		return
	}

	ch := clients[0]
	var results []string

	// 支持批量 SET 设置
	for key, val := range req {
		sql := fmt.Sprintf("SET %s = %v", key, val)
		if err := ch.ExecuteDDL(sql); err != nil {
			results = append(results, fmt.Sprintf("FAILED: %s = %v: %v", key, val, err))
		} else {
			results = append(results, fmt.Sprintf("OK: %s = %v", key, val))
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "config updated",
		"results": results,
	})
}

func listUsers(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no nodes"})
		return
	}
	users, err := clients[0].Query("SELECT name, storage, auth_type FROM system.users")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": users})
}

// generateSkewSuggestions 生成数据偏斜优化建议
func generateSkewSuggestions(shards []map[string]interface{}, disks []map[string]interface{}) []map[string]interface{} {
	var suggestions []map[string]interface{}

	// 检查分片偏斜
	for _, s := range shards {
		skew, _ := s["skew_pct"].(float64)
		if math.Abs(skew) > 30 {
			severity := "medium"
			if math.Abs(skew) > 60 {
				severity = "high"
			}
			direction := "过多"
			if skew < 0 {
				direction = "过少"
			}
			suggestions = append(suggestions, map[string]interface{}{
				"type":     "分片数据倾斜",
				"target":   fmt.Sprintf("分片 %v", s["shard_num"]),
				"detail":   fmt.Sprintf("分片 %v 数据量%s (偏斜 %.1f%%)。建议执行数据重分布操作。", s["shard_num"], direction, skew),
				"severity": severity,
			})
		}
	}

	// 检查磁盘偏斜
	var minUsage, maxUsage float64 = 100, 0
	var minDisk, maxDisk string
	for _, d := range disks {
		usage, _ := d["usage_pct"].(float64)
		if usage < minUsage { minUsage = usage; minDisk, _ = d["name"].(string) }
		if usage > maxUsage { maxUsage = usage; maxDisk, _ = d["name"].(string) }
	}
	if maxUsage-minUsage > 20 {
		suggestions = append(suggestions, map[string]interface{}{
			"type":     "磁盘不均衡",
			"target":   fmt.Sprintf("%s vs %s", maxDisk, minDisk),
			"detail":   fmt.Sprintf("%s 使用率 %.1f%%，%s 使用率 %.1f%%，差距 %.1f%%。建议迁移部分数据到低负载磁盘。", maxDisk, maxUsage, minDisk, minUsage, maxUsage-minUsage),
			"severity": "medium",
		})
	}

	return suggestions
}
