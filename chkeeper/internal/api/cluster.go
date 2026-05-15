package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/chkeeper/chkeeper/internal/chclient"
	"github.com/chkeeper/chkeeper/internal/model"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
	clustersvc "github.com/chkeeper/chkeeper/internal/service"
	"github.com/chkeeper/chkeeper/pkg/logger"
	"github.com/gin-gonic/gin"
)

// testConnection 测试连接
func testConnection(c *gin.Context) {
	var req struct {
		Hosts    string `json:"hosts"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	hostsJSON := chclient.BuildHostsJSON(req.Hosts, req.User, req.Password)
	clients := chclient.ParseHosts(hostsJSON)
	if len(clients) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid hosts format"})
		return
	}

	ch := clients[0]
	logger.Infof("testConnection: probing %s:%d", ch.Host(), ch.Port())

	if err := ch.Ping(); err != nil {
		logger.Warnf("testConnection: ping failed: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"connected": false,
			"error":     err.Error(),
			"host":      ch.Host(),
			"port":      ch.Port(),
		})
		return
	}

	ver, _ := ch.GetVersion()
	metrics, err := ch.Query("SELECT metric, value FROM system.metrics LIMIT 5")
	if err != nil {
		metrics = nil
	}

	logger.Infof("testConnection: %s:%d online, version=%s", ch.Host(), ch.Port(), ver)
	c.JSON(http.StatusOK, gin.H{
		"connected": true,
		"version":   ver,
		"host":      ch.Host(),
		"port":      ch.Port(),
		"metrics":   metrics,
	})
}

// ========== 集群管理 ==========

func createCluster(c *gin.Context) {
	var req clustersvc.CreateClusterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cluster, err := clusterSvc.RegisterCluster(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": cluster})
}

func listClusters(c *gin.Context) {
	clusters, err := clusterSvc.ListClusters()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": clusters})
}

func getCluster(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cluster})
}

func deleteCluster(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if err := clusterSvc.DeleteCluster(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

func getClusterStatus(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	status, err := clusterSvc.GetClusterStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": status})
}

func getClusterTopology(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	topology, err := clusterSvc.GetTopology(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": topology})
}

func getClusterNodes(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var nodes []model.Node
	sqlite.DB.Where("cluster_id = ?", id).Find(&nodes)
	c.JSON(http.StatusOK, gin.H{"data": nodes})
}

// ========== 扩容 ==========

func scaleOut(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		Type     string   `json:"type"` // shard / replica
		ShardNum int      `json:"shard_num"`
		Nodes    []string `json:"nodes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := clusterSvc.ScaleOut(uint(id), req.Type, req.ShardNum, req.Nodes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "scale-out initiated"})
}

func scaleUpDisk(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		NodeID   uint   `json:"node_id"`
		DiskName string `json:"disk_name"`
		DiskType string `json:"disk_type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	config := map[string]interface{}{
		"disk_name": req.DiskName,
		"disk_type": req.DiskType,
	}
	if err := clusterSvc.ScaleUp(uint(id), req.NodeID, "disk", config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "disk scale-up initiated"})
}

func scaleUpMemory(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		NodeID         uint   `json:"node_id"`
		MaxMemoryUsage string `json:"max_memory_usage"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	config := map[string]interface{}{
		"max_memory_usage": req.MaxMemoryUsage,
	}
	if err := clusterSvc.ScaleUp(uint(id), req.NodeID, "memory", config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "memory scale-up initiated"})
}

func scaleUpCPU(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		NodeID          uint   `json:"node_id"`
		MaxThreadPoolSize string `json:"max_thread_pool_size"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	config := map[string]interface{}{
		"max_thread_pool_size": req.MaxThreadPoolSize,
	}
	if err := clusterSvc.ScaleUp(uint(id), req.NodeID, "cpu", config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "cpu scale-up initiated"})
}

func getScaleSuggestions(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	status, err := clusterSvc.GetClusterStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	suggestions := []map[string]interface{}{}

	// 分析 metrics
	if metrics, ok := status["metrics"]; ok {
		metricsMap, _ := metrics.(map[string]float64)

		// CPU 分析：Query 线程数 vs CPU 使用率
		if queryThreads, ok := metricsMap["QueryThread"]; ok {
			if cpuTime, ok := metricsMap["OSUserTime"]; ok {
				if cpuTime > 0.8 {
					suggestions = append(suggestions, map[string]interface{}{
						"type":       "cpu",
						"severity":   "high",
						"current":    fmt.Sprintf("OSUserTime=%.2f, QueryThreads=%.0f", cpuTime, queryThreads),
						"suggestion": "CPU 使用率过高，建议水平扩容增加节点或纵向升配增加 CPU 核数",
					})
				} else if cpuTime > 0.6 {
					suggestions = append(suggestions, map[string]interface{}{
						"type":       "cpu",
						"severity":   "medium",
						"current":    fmt.Sprintf("OSUserTime=%.2f", cpuTime),
						"suggestion": "CPU 使用率偏高，建议关注或提前规划扩容",
					})
				}
			}
		}

		// 内存分析
		if memTrack, ok := metricsMap["MemoryTracking"]; ok {
			if osMemTotal, ok := metricsMap["OSMemoryTotal"]; ok {
				if osMemFree, ok := metricsMap["OSMemoryFree"]; ok {
					memUsage := (osMemTotal - osMemFree) / osMemTotal
					if memUsage > 0.85 {
						suggestions = append(suggestions, map[string]interface{}{
							"type":       "memory",
							"severity":   "high",
							"current":    fmt.Sprintf("MemoryTracking=%.0f, OS自由内存 %.0f/%.0f (%.1f%%)", memTrack, osMemFree, osMemTotal, memUsage*100),
							"suggestion": "内存使用率超过 85%，建议增加内存或关联合并数，限制 max_memory_usage",
						})
					} else if memUsage > 0.7 {
						suggestions = append(suggestions, map[string]interface{}{
							"type":       "memory",
							"severity":   "medium",
							"current":    fmt.Sprintf("内存使用率 %.1f%%", memUsage*100),
							"suggestion": "内存使用率偏高，建议监控并考虑扩容",
						})
					}
				}
			}
		}

		// Merge 分析
		if mergeCount, ok := metricsMap["Merge"]; ok {
			if mergeCount > 20 {
				suggestions = append(suggestions, map[string]interface{}{
					"type":       "merge",
					"severity":   "medium",
					"current":    fmt.Sprintf("当前 Merge 数: %.0f", mergeCount),
					"suggestion": "Merge 数较高，建议调整 background_pool_size 或检查写入频率",
				})
			}
		}
	}

	// 磁盘分析
	if disks, ok := status["disks"]; ok {
		disksList, _ := disks.([]map[string]interface{})
		for _, d := range disksList {
			freeSpace, _ := d["free_space"].(float64)
			totalSpace, _ := d["total_space"].(float64)
			if totalSpace > 0 {
				usage := (totalSpace - freeSpace) / totalSpace
				if usage > 0.85 {
					name, _ := d["name"].(string)
					suggestions = append(suggestions, map[string]interface{}{
						"type":       "disk",
						"severity":   "high",
						"current":    fmt.Sprintf("磁盘 %s 使用率 %.1f%%", name, usage*100),
						"suggestion": fmt.Sprintf("磁盘 %s 使用率超过 85%%，建议扩容磁盘或清理过期数据", name),
					})
				}
			}
		}
	}

	// 如果没有具体建议，返回默认建议
	if len(suggestions) == 0 {
		suggestions = append(suggestions, map[string]interface{}{
			"type":       "info",
			"severity":   "low",
			"suggestion": "当前资源使用正常，无需扩容",
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": suggestions})
}

// ========== 监控指标 ==========

func getMetrics(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	status, err := clusterSvc.GetClusterStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if metrics, ok := status["metrics"]; ok {
		c.JSON(http.StatusOK, gin.H{"data": metrics})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{}})
}

func getDiskMetrics(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	status, err := clusterSvc.GetClusterStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if disks, ok := status["disks"]; ok {
		c.JSON(http.StatusOK, gin.H{"data": disks})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
}

func getReplicaMetrics(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	status, err := clusterSvc.GetClusterStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if replicas, ok := status["replicas"]; ok {
		c.JSON(http.StatusOK, gin.H{"data": replicas})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
}

// ========== 查询管理 ==========

func getRunningQueries(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
		return
	}
	queries, err := clients[0].GetProcesses()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": queries})
}

func getSlowQueries(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	cluster, err := clusterSvc.GetCluster(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
		return
	}
	limit := c.DefaultQuery("limit", "50")
	logs, err := clients[0].GetQueryLog(50, "")
	_ = limit
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": logs})
}

func killQuery(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	queryID := c.Param("qid")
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
	if err := clients[0].KillQuery(queryID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "query killed"})
}

func executeQuery(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		SQL string `json:"sql"`
	}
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
	result, err := clients[0].Query(req.SQL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}
