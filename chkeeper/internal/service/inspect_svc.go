package service

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/chkeeper/chkeeper/internal/chclient"
	"github.com/chkeeper/chkeeper/internal/model"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
)

// InspectService SQL 巡检服务
type InspectService struct{}

func NewInspectService() *InspectService {
	return &InspectService{}
}

// RunInspection 执行巡检
func (s *InspectService) RunInspection(clusterID uint, mode string, timeRange string) (int, error) {
	// 获取集群信息
	var cluster model.Cluster
	if err := sqlite.DB.First(&cluster, clusterID).Error; err != nil {
		return 0, fmt.Errorf("cluster not found: %w", err)
	}

	// 获取第一个可用节点
	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		return 0, fmt.Errorf("no available nodes")
	}
	ch := clients[0]

	// 获取查询日志
	since := time.Now().AddDate(0, 0, -1).Format("2006-01-02 00:00:00")
	if timeRange != "" {
		since = timeRange
	}
	logs, err := ch.GetQueryLog(500, since)
	if err != nil {
		return 0, fmt.Errorf("get query log error: %w", err)
	}

	// 执行所有内置规则
	rules := s.getBuiltinRules()
	var totalFindings int
	for _, log := range logs {
		for _, rule := range rules {
			if finding := rule.Detect(log, ch); finding != nil {
				finding.ClusterID = clusterID
				finding.DetectedAt = time.Now()
				if err := sqlite.DB.Create(finding).Error; err == nil {
					totalFindings++
				}
			}
		}
	}

	return totalFindings, nil
}

// InspectionRule 巡检规则接口
type InspectionRule struct {
	ID          string
	Name        string
	Severity    string
	Category    string
	Description string
	Detect      func(queryLog map[string]interface{}, ch *chclient.Client) *model.InspectionFinding
}

// getBuiltinRules 获取内置规则
func (s *InspectService) getBuiltinRules() []InspectionRule {
	return []InspectionRule{
		{
			ID:          "R001",
			Name:        "全表扫描",
			Severity:    "critical",
			Category:    "full_scan",
			Description: "查询扫描了表中绝大部分数据，缺少有效的过滤条件",
			Detect:      detectFullScan,
		},
		{
			ID:          "R002",
			Name:        "时间跨度过大",
			Severity:    "critical",
			Category:    "time_range",
			Description: "查询涉及的时间范围过大，应利用分区裁剪缩小扫描范围",
			Detect:      detectLargeTimeRange,
		},
		{
			ID:          "R003",
			Name:        "大结果集",
			Severity:    "warning",
			Category:    "result_size",
			Description: "查询返回了过多行数据，应添加 LIMIT 或聚合",
			Detect:      detectBigResult,
		},
		{
			ID:          "R004",
			Name:        "高内存查询",
			Severity:    "critical",
			Category:    "memory",
			Description: "查询消耗了大量内存，可能导致 OOM",
			Detect:      detectHighMemory,
		},
		{
			ID:          "R005",
			Name:        "慢查询",
			Severity:    "warning",
			Category:    "slow_query",
			Description: "查询耗时过长，需要优化",
			Detect:      detectSlowQuery,
		},
		{
			ID:          "R007",
			Name:        "笛卡尔积",
			Severity:    "critical",
			Category:    "cartesian",
			Description: "检测到 CROSS JOIN 或无 JOIN KEY 的查询",
			Detect:      detectCartesian,
		},
		{
			ID:          "R009",
			Name:        "ORDER BY 无 LIMIT",
			Severity:    "warning",
			Category:    "order_no_limit",
			Description: "有 ORDER BY 但没有 LIMIT，可能导致大量数据排序",
			Detect:      detectOrderNoLimit,
		},
		{
			ID:          "R010",
			Name:        "SELECT * 查询",
			Severity:    "info",
			Category:    "select_star",
			Description: "使用 SELECT * 查询了所有列，应只查询需要的列",
			Detect:      detectSelectStar,
		},
	}
}

// R001: 全表扫描检测
func detectFullScan(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	readRows, _ := log["read_rows"].(float64)
	if readRows < 1000000 { // 低于100万行不检测
		return nil
	}

	// 简化判断：如果读取行数超过100万且查询中没有 WHERE 关键字
	query, _ := log["query"].(string)
	if query == "" {
		return nil
	}

	// 检查是否有有效的 WHERE 条件（简化版）
	hasWhere := false
	for _, keyword := range []string{"WHERE", "where", "PREWHERE", "prewhere"} {
		if containsKeyword(query, keyword) {
			hasWhere = true
			break
		}
	}

	// 如果没有 WHERE 且读取大量行，标记为全表扫描
	scanRatio := 1.0
	if !hasWhere && readRows > 5000000 {
		detail, _ := json.Marshal(map[string]interface{}{
			"read_rows":  readRows,
			"scan_ratio": scanRatio,
			"has_where":  hasWhere,
		})

		advice := model.Advice{
			Title:       "检测到全表扫描",
			Description: fmt.Sprintf("查询扫描了 %.0f 行数据，缺少有效过滤条件", readRows),
			Before:      query,
			Confidence:  0.85,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "建议添加 WHERE 条件缩小查询范围"},
				{Type: "index_hint", Description: "检查是否可以利用分区键或索引"},
				{Type: "config_change", Description: "考虑使用 PREWHERE 替代 WHERE 提高过滤效率"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R001",
			RuleName:      "全表扫描",
			Severity:      "critical",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R002: 时间跨度过大检测
func detectLargeTimeRange(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	readRows, _ := log["read_rows"].(float64)
	if readRows < 1000000 {
		return nil
	}

	query, _ := log["query"].(string)
	if query == "" {
		return nil
	}

	// 检查是否有日期过滤条件
	hasDateFilter := false
	datePatterns := []string{"today()", "yesterday()", "now()", "toDateTime", "toDate",
		"event_date", "created_at", "timestamp", "date >=", "date <=", "date >=", "date <="}
	for _, p := range datePatterns {
		if containsKeyword(query, p) {
			hasDateFilter = true
			break
		}
	}

	if !hasDateFilter && readRows > 10000000 {
		detail, _ := json.Marshal(map[string]interface{}{
			"read_rows":       readRows,
			"has_date_filter": hasDateFilter,
		})

		advice := model.Advice{
			Title:       "查询时间跨度过大",
			Description: fmt.Sprintf("查询读取了 %.0f 行但缺少日期过滤，建议添加分区键过滤条件", readRows),
			Before:      query,
			Confidence:  0.75,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "建议添加日期范围过滤，如 WHERE event_date >= today() - 7"},
				{Type: "config_change", Description: "利用分区裁剪减少扫描量"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R002",
			RuleName:      "时间跨度过大",
			Severity:      "critical",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R003: 大结果集检测
func detectBigResult(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	resultRows, _ := log["result_rows"].(float64)
	if resultRows > 1000000 { // 超过100万行
		readRows, _ := log["read_rows"].(float64)
		detail, _ := json.Marshal(map[string]interface{}{
			"result_rows": resultRows,
			"read_rows":   readRows,
		})

		query, _ := log["query"].(string)
		advice := model.Advice{
			Title:       "查询返回结果集过大",
			Description: fmt.Sprintf("查询返回 %.0f 行结果，可能不是最终需要的输出", resultRows),
			Before:      query,
			Confidence:  0.9,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "建议添加 LIMIT 限制返回行数"},
				{Type: "sql_rewrite", Description: "考虑使用聚合函数减少输出行数"},
				{Type: "sql_rewrite", Description: "使用 MATERIALIZE VIEW 预计算聚合结果"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R003",
			RuleName:      "大结果集",
			Severity:      "warning",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R004: 高内存查询检测
func detectHighMemory(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	memoryUsage, _ := log["memory_usage"].(float64)
	// ClickHouse 返回的是字节数，10GB 阈值
	if memoryUsage > 10*1024*1024*1024 {
		detail, _ := json.Marshal(map[string]interface{}{
			"memory_usage_bytes": memoryUsage,
			"memory_usage_gb":    fmt.Sprintf("%.2f", memoryUsage/1024/1024/1024),
		})

		query, _ := log["query"].(string)
		advice := model.Advice{
			Title:       "查询内存使用过高",
			Description: fmt.Sprintf("查询消耗 %.2f GB 内存，可能导致 OOM", memoryUsage/1024/1024/1024),
			Before:      query,
			Confidence:  0.95,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "减少中间结果集大小"},
				{Type: "config_change", Description: "设置 max_memory_usage 限制单查询内存"},
				{Type: "sql_rewrite", Description: "优化 GROUP BY，使用 GROUP BY ... WITH TOTALS 替代嵌套查询"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R004",
			RuleName:      "高内存查询",
			Severity:      "critical",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R005: 慢查询检测
func detectSlowQuery(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	durationMs, _ := log["query_duration_ms"].(float64)
	if durationMs > 60000 { // 超过60秒
		readRows, _ := log["read_rows"].(float64)
		detail, _ := json.Marshal(map[string]interface{}{
			"duration_ms": durationMs,
			"duration_s":  durationMs / 1000,
			"read_rows":   readRows,
		})

		query, _ := log["query"].(string)
		advice := model.Advice{
			Title:       "查询执行时间过长",
			Description: fmt.Sprintf("查询耗时 %.1f 秒，扫描 %.0f 行", durationMs/1000, readRows),
			Before:      query,
			Confidence:  0.9,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "使用 EXPLAIN 分析查询计划"},
				{Type: "sql_rewrite", Description: "优化 JOIN 顺序，避免子查询"},
				{Type: "config_change", Description: "增加 max_execution_time 限制查询超时"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R005",
			RuleName:      "慢查询",
			Severity:      "warning",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R007: 笛卡尔积检测
func detectCartesian(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	query, _ := log["query"].(string)
	if query == "" {
		return nil
	}

	hasCrossJoin := false
	for _, pattern := range []string{"CROSS JOIN", "cross join"} {
		if containsKeyword(query, pattern) {
			hasCrossJoin = true
			break
		}
	}

	if hasCrossJoin {
		readRows, _ := log["read_rows"].(float64)
		detail, _ := json.Marshal(map[string]interface{}{
			"read_rows": readRows,
			"join_type": "CROSS JOIN",
		})

		advice := model.Advice{
			Title:       "检测到笛卡尔积",
			Description: "查询使用了 CROSS JOIN，会产生大量中间结果",
			Before:      query,
			Confidence:  0.95,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "改用 INNER JOIN 并添加 JOIN KEY"},
				{Type: "sql_rewrite", Description: "使用 IN 子句替代 CROSS JOIN"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R007",
			RuleName:      "笛卡尔积",
			Severity:      "critical",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R009: ORDER BY 无 LIMIT
func detectOrderNoLimit(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	query, _ := log["query"].(string)
	readRows, _ := log["read_rows"].(float64)
	if query == "" || readRows < 1000000 {
		return nil
	}

	hasOrderBy := containsKeyword(query, "ORDER BY") || containsKeyword(query, "order by")
	hasLimit := containsKeyword(query, "LIMIT") || containsKeyword(query, "limit")

	if hasOrderBy && !hasLimit {
		detail, _ := json.Marshal(map[string]interface{}{
			"read_rows": readRows,
		})

		advice := model.Advice{
			Title:       "ORDER BY 无 LIMIT",
			Description: fmt.Sprintf("查询对 %.0f 行数据排序但没有 LIMIT，浪费资源", readRows),
			Before:      query,
			Confidence:  0.8,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "添加 LIMIT 限制排序后的返回行数"},
				{Type: "sql_rewrite", Description: "使用 ORDER BY ... LIMIT n BY 提升效率"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R009",
			RuleName:      "ORDER BY 无 LIMIT",
			Severity:      "warning",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// R010: SELECT * 查询
func detectSelectStar(log map[string]interface{}, ch *chclient.Client) *model.InspectionFinding {
	query, _ := log["query"].(string)
	if query == "" {
		return nil
	}

	// 简化检测：是否包含 SELECT *
	hasSelectStar := false
	for _, pattern := range []string{"SELECT *", "select *", "SELECT\t*"} {
		if containsKeyword(query, pattern) {
			hasSelectStar = true
			break
		}
	}

	if hasSelectStar {
		readRows, _ := log["read_rows"].(float64)
		resultRows, _ := log["result_rows"].(float64)
		detail, _ := json.Marshal(map[string]interface{}{
			"read_rows":   readRows,
			"result_rows": resultRows,
		})

		advice := model.Advice{
			Title:       "使用了 SELECT * 查询",
			Description: "应只查询需要的列，减少网络传输和内存消耗",
			Before:      query,
			Confidence:  0.7,
			Actions: []model.Action{
				{Type: "sql_rewrite", Description: "将 SELECT * 替换为具体列名"},
			},
		}
		adviceJSON, _ := json.Marshal(advice)

		return &model.InspectionFinding{
			RuleID:        "R010",
			RuleName:      "SELECT * 查询",
			Severity:      "info",
			QueryID:       fmt.Sprintf("%v", log["query_id"]),
			QueryText:     query,
			User:          fmt.Sprintf("%v", log["user"]),
			Database:      fmt.Sprintf("%v", log["databases"]),
			FindingDetail: string(detail),
			Advice:        string(adviceJSON),
		}
	}
	return nil
}

// containsKeyword 检查 SQL 是否包含关键字（大小写不敏感）
func containsKeyword(sql, keyword string) bool {
	s := stringsToLower(sql)
	k := stringsToLower(keyword)
	return len(s) >= len(k) && findSubstring(s, k)
}

func stringsToLower(s string) string {
	result := make([]byte, len(s))
	for i, c := range s {
		if c >= 'A' && c <= 'Z' {
			result[i] = byte(c + 32)
		} else {
			result[i] = byte(c)
		}
	}
	return string(result)
}

func findSubstring(s, substr string) bool {
	if len(substr) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Suppress unused import
var _ = math.E
var _ = time.Second
