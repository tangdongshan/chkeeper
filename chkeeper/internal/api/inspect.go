package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/chkeeper/chkeeper/internal/model"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
	"github.com/gin-gonic/gin"
)

// ========== SQL 巡检 ==========

func runInspection(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		Mode      string `json:"mode"`       // realtime/daily/manual
		TimeRange string `json:"time_range"` // e.g. "2026-01-01 00:00:00"
	}
	c.ShouldBindJSON(&req)
	if req.Mode == "" {
		req.Mode = "manual"
	}

	count, err := inspectSvc.RunInspection(uint(id), req.Mode, req.TimeRange)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"findings_count": count, "mode": req.Mode}})
}

func getFindings(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	severity := c.Query("severity")
	status := c.Query("status")
	ruleID := c.Query("rule_id")

	var findings []model.InspectionFinding
	query := sqlite.DB.Where("cluster_id = ?", id)

	if severity != "" {
		query = query.Where("severity = ?", severity)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if ruleID != "" {
		query = query.Where("rule_id = ?", ruleID)
	}

	query.Order("detected_at DESC").Limit(100).Find(&findings)
	c.JSON(http.StatusOK, gin.H{"data": findings})
}

func getFindingDetail(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	fid, _ := strconv.Atoi(c.Param("fid"))

	var finding model.InspectionFinding
	if err := sqlite.DB.Where("cluster_id = ? AND id = ?", id, fid).First(&finding).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "finding not found"})
		return
	}

	// 解析 advice JSON
	var advice model.Advice
	if finding.Advice != "" {
		json.Unmarshal([]byte(finding.Advice), &advice)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":   finding,
		"advice": advice,
	})
}

func updateFinding(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	fid, _ := strconv.Atoi(c.Param("fid"))

	var req struct {
		Status string `json:"status"` // open/acknowledged/resolved/ignored
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := sqlite.DB.Model(&model.InspectionFinding{}).Where("cluster_id = ? AND id = ?", id, fid).Update("status", req.Status).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "updated"})
}

func getInspectionRules(c *gin.Context) {
	var rules []model.InspectionRule
	sqlite.DB.Find(&rules)

	// 如果没有规则，初始化内置规则
	if len(rules) == 0 {
		builtinRules := []model.InspectionRule{
			{RuleID: "R001", Name: "全表扫描", Severity: "critical", Category: "full_scan", Description: "查询扫描了绝大部分数据", Enabled: true, IsBuiltin: true},
			{RuleID: "R002", Name: "时间跨度过大", Severity: "critical", Category: "time_range", Description: "查询涉及的时间范围过大", Enabled: true, IsBuiltin: true},
			{RuleID: "R003", Name: "大结果集", Severity: "warning", Category: "result_size", Description: "查询返回过多行数据", Enabled: true, IsBuiltin: true},
			{RuleID: "R004", Name: "高内存查询", Severity: "critical", Category: "memory", Description: "查询消耗大量内存", Enabled: true, IsBuiltin: true},
			{RuleID: "R005", Name: "慢查询", Severity: "warning", Category: "slow_query", Description: "查询耗时过长", Enabled: true, IsBuiltin: true},
			{RuleID: "R007", Name: "笛卡尔积", Severity: "critical", Category: "cartesian", Description: "CROSS JOIN 产生大量中间结果", Enabled: true, IsBuiltin: true},
			{RuleID: "R009", Name: "ORDER BY 无 LIMIT", Severity: "warning", Category: "order_no_limit", Description: "有排序但无限制", Enabled: true, IsBuiltin: true},
			{RuleID: "R010", Name: "SELECT * 查询", Severity: "info", Category: "select_star", Description: "查询所有列", Enabled: true, IsBuiltin: true},
		}
		for _, r := range builtinRules {
			sqlite.DB.Create(&r)
		}
		sqlite.DB.Find(&rules)
	}

	c.JSON(http.StatusOK, gin.H{"data": rules})
}

func getInspectStats(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))

	var criticalCount, warningCount, infoCount int64
	sqlite.DB.Model(&model.InspectionFinding{}).Where("cluster_id = ? AND severity = ? AND status = ?", id, "critical", "open").Count(&criticalCount)
	sqlite.DB.Model(&model.InspectionFinding{}).Where("cluster_id = ? AND severity = ? AND status = ?", id, "warning", "open").Count(&warningCount)
	sqlite.DB.Model(&model.InspectionFinding{}).Where("cluster_id = ? AND severity = ? AND status = ?", id, "info", "open").Count(&infoCount)

	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"critical": criticalCount,
		"warning":  warningCount,
		"info":     infoCount,
		"total":    criticalCount + warningCount + infoCount,
	}})
}
