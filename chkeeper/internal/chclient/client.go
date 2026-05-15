package chclient

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

// Client ClickHouse HTTP 客户端
type Client struct {
	host     string
	port     int
	user     string
	password string
	client   *resty.Client
}

// NewClient 创建 ClickHouse HTTP 客户端
func NewClient(host string, port int, user, password string) *Client {
	c := resty.New()
	c.SetTimeout(30 * time.Second)
	c.SetBasicAuth(user, password)
	c.SetHeader("Accept", "application/json")
	return &Client{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		client:   c,
	}
}

func (c *Client) baseURL() string {
	return fmt.Sprintf("http://%s:%d", c.host, c.port)
}

// Host 返回主机地址
func (c *Client) Host() string { return c.host }

// Port 返回端口
func (c *Client) Port() int { return c.port }

// Query 执行查询并返回结果
func (c *Client) Query(sql string) ([]map[string]interface{}, error) {
	resp, err := c.client.R().
		SetQueryParam("query", sql).
		SetQueryParam("default_format", "JSON").
		Post(c.baseURL())
	if err != nil {
		return nil, fmt.Errorf("clickhouse query error: %w", err)
	}
	if resp.IsError() {
		return nil, fmt.Errorf("clickhouse query failed (%d): %s", resp.StatusCode(), resp.String())
	}

	var result struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		// 尝试直接解析为数组
		var data []map[string]interface{}
		if err2 := json.Unmarshal(resp.Body(), &data); err2 != nil {
			return nil, fmt.Errorf("parse response error: %w", err)
		}
		return data, nil
	}
	return result.Data, nil
}

// Ping 检查连接
func (c *Client) Ping() error {
	resp, err := c.client.R().
		SetQueryParam("query", "SELECT 1").
		Get(c.baseURL())
	if err != nil {
		return fmt.Errorf("ping error: %w", err)
	}
	if resp.IsError() {
		return fmt.Errorf("ping failed (%d): %s", resp.StatusCode(), resp.String())
	}
	return nil
}

// GetClusterInfo 获取集群信息
func (c *Client) GetClusterInfo() ([]map[string]interface{}, error) {
	sql := `SELECT cluster, shard_num, shard_weight, replica_num, host_name, host_address, port, is_local FROM system.clusters ORDER BY cluster, shard_num, replica_num`
	return c.Query(sql)
}

// GetMetrics 获取实时指标
func (c *Client) GetMetrics() (map[string]interface{}, error) {
	result := make(map[string]interface{})

	// system.metrics
	metrics, err := c.Query("SELECT metric, value FROM system.metrics")
	if err == nil {
		metricsMap := make(map[string]float64)
		for _, m := range metrics {
			if k, ok := m["metric"].(string); ok {
				if v, ok := m["value"].(float64); ok {
					metricsMap[k] = v
				}
			}
		}
		result["metrics"] = metricsMap
	}

	// system.asynchronous_metrics
	asyncMetrics, err := c.Query("SELECT metric, value FROM system.asynchronous_metrics WHERE metric IN ('jemalloc.resident','OSMemoryFree','OSMemoryTotal','OSUserTime','OSSystemTime','Uptime')")
	if err == nil {
		asyncMap := make(map[string]float64)
		for _, m := range asyncMetrics {
			if k, ok := m["metric"].(string); ok {
				if v, ok := m["value"].(float64); ok {
					asyncMap[k] = v
				}
			}
		}
		result["async_metrics"] = asyncMap
	}

	return result, nil
}

// GetQueryLog 获取查询日志
func (c *Client) GetQueryLog(limit int, since string) ([]map[string]interface{}, error) {
	sql := fmt.Sprintf(`SELECT query_id, query, query_duration_ms, read_rows, read_bytes, result_rows, result_bytes, memory_usage, databases, user, query_kind FROM system.query_log WHERE type = 'QueryFinish' AND query_kind = 'Select'`)
	if since != "" {
		sql += fmt.Sprintf(" AND event_time >= '%s'", since)
	}
	sql += fmt.Sprintf(" ORDER BY query_duration_ms DESC LIMIT %d", limit)
	return c.Query(sql)
}

// GetProcesses 获取运行中查询
func (c *Client) GetProcesses() ([]map[string]interface{}, error) {
	// CH 25.3 移除了 tables, query_start_time 列
	sql := `SELECT query_id, query, user, elapsed, read_rows, read_bytes, memory_usage, now() - elapsed AS query_start_time FROM system.processes ORDER BY elapsed DESC`
	return c.Query(sql)
}

// GetDiskInfo 获取磁盘信息
func (c *Client) GetDiskInfo() ([]map[string]interface{}, error) {
	sql := `SELECT name, path, formatReadableSize(free_space) as free, formatReadableSize(total_space) as total, keep_free_space, free_space, total_space FROM system.disks`
	return c.Query(sql)
}

// GetReplicaStatus 获取副本状态
func (c *Client) GetReplicaStatus() ([]map[string]interface{}, error) {
	sql := `SELECT database, table, is_leader, is_readonly, absolute_delay, relative_delay, zookeeper_path, replica_name FROM system.replicas`
	return c.Query(sql)
}

// GetPartsDistribution 获取 Part 分布（用于数据均衡分析）
func (c *Client) GetPartsDistribution() ([]map[string]interface{}, error) {
	// 先查集群名，再用具体名称代替 {cluster} 宏（CH 25.3 不支持宏）
	clusterRows, err := c.Query("SELECT cluster FROM system.clusters LIMIT 1")
	clusterName := "{cluster}"
	if err == nil && len(clusterRows) > 0 {
		if name, ok := clusterRows[0]["cluster"].(string); ok && name != "" {
			clusterName = name
		}
	}
	sql := fmt.Sprintf(`SELECT database, table, partition, shardNum() as shard_num, count() as part_count, sum(rows) as total_rows, formatReadableSize(sum(bytes_on_disk)) as total_size, sum(bytes_on_disk) as bytes_on_disk FROM clusterAllReplicas('%s', system.parts) WHERE active AND database != 'system' GROUP BY database, table, partition, shardNum() ORDER BY database, table, total_rows DESC`, clusterName)
	return c.Query(sql)
}

// KillQuery 终止查询
func (c *Client) KillQuery(queryID string) error {
	sql := fmt.Sprintf("KILL QUERY WHERE query_id = '%s'", queryID)
	_, err := c.Query(sql)
	return err
}

// ExecuteDDL 执行 DDL
func (c *Client) ExecuteDDL(ddl string) error {
	resp, err := c.client.R().
		SetQueryParam("query", ddl).
		Post(c.baseURL())
	if err != nil {
		return fmt.Errorf("execute ddl error: %w", err)
	}
	if resp.IsError() {
		return fmt.Errorf("execute ddl failed (%d): %s", resp.StatusCode(), resp.String())
	}
	return nil
}

// GetTableInfo 获取表信息
func (c *Client) GetTableInfo(database, table string) ([]map[string]interface{}, error) {
	sql := fmt.Sprintf(`SELECT name, engine, partition_key, sorting_key, primary_key, total_rows, total_bytes FROM system.tables WHERE database = '%s' AND name = '%s'`, database, table)
	return c.Query(sql)
}

// GetTableSize 获取表大小
func (c *Client) GetTableSize() ([]map[string]interface{}, error) {
	sql := `SELECT database, table, sum(rows) as rows, formatReadableSize(sum(bytes_on_disk)) as size, sum(bytes_on_disk) as bytes, count() as parts FROM system.parts WHERE active GROUP BY database, table ORDER BY bytes DESC LIMIT 50`
	return c.Query(sql)
}

// GetVersion 获取 ClickHouse 版本
func (c *Client) GetVersion() (string, error) {
	rows, err := c.Query("SELECT version() as ver")
	if err != nil {
		return "", err
	}
	if len(rows) > 0 {
		if v, ok := rows[0]["ver"].(string); ok {
			return v, nil
		}
	}
	return "", fmt.Errorf("cannot get version")
}

// QueryAllNodes 查询集群所有节点（去重），用于跨节点聚合
func QueryAllNodes(clients []*Client, sql string) ([]map[string]interface{}, error) {
	if len(clients) == 0 {
		return nil, fmt.Errorf("no clients available")
	}
	return clients[0].Query(sql)
}

// RunBackup 调用 clickhouse-backup CLI 执行备份
func RunBackup(configPath, operation string, args ...string) (string, error) {
	execPath := os.Getenv("CLICKHOUSE_BACKUP_BIN")
	if execPath == "" {
		execPath = "clickhouse-backup"
	}

	cmdArgs := append([]string{"--config", configPath, operation}, args...)
	cmd := exec.Command(execPath, cmdArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("clickhouse-backup %s failed: %w\n%s", operation, err, output)
	}
	return string(output), nil
}

// ParseHosts 解析主机列表
func ParseHosts(hostsJSON string) []*Client {
	var hosts []struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal([]byte(hostsJSON), &hosts); err != nil {
		return nil
	}
	var clients []*Client
	for _, h := range hosts {
		port := h.Port
		if port == 0 {
			port = 8123
		}
		clients = append(clients, NewClient(h.Host, port, h.User, h.Password))
	}
	return clients
}

// BuildHostsJSON 构建主机 JSON
func BuildHostsJSON(hostPortStr, user, password string) string {
	parts := strings.Split(hostPortStr, ",")
	var hosts []map[string]interface{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		host := p
		port := 8123
		if idx := strings.LastIndex(p, ":"); idx > 0 {
			host = p[:idx]
			fmt.Sscanf(p[idx+1:], "%d", &port)
		}
		hosts = append(hosts, map[string]interface{}{
			"host":     host,
			"port":     port,
			"user":     user,
			"password": password,
		})
	}
	data, _ := json.Marshal(hosts)
	return string(data)
}
