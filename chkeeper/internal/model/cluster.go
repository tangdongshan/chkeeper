package model

import (
	"encoding/json"
	"time"
)

// Cluster 集群注册信息
type Cluster struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	Name             string    `gorm:"uniqueIndex;not null" json:"name"`
	Hosts            string    `gorm:"type:text" json:"hosts"`              // JSON [{host,port,user,password}]
	KeeperHosts      string    `gorm:"type:text" json:"keeper_hosts"`       // JSON [{host,port}]
	ClickHouseVersion string   `json:"clickhouse_version"`
	ShardCount       int       `json:"shard_count"`
	ReplicaCount     int       `json:"replica_count"`
	Status           string    `gorm:"default:unknown" json:"status"`       // online/offline/degraded
	DeployMode       string    `gorm:"default:import" json:"deploy_mode"`   // import/create
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (c *Cluster) GetHosts() []map[string]interface{} {
	var hosts []map[string]interface{}
	json.Unmarshal([]byte(c.Hosts), &hosts)
	return hosts
}

// Node 节点信息（自动发现）
type Node struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	ClusterID         uint      `gorm:"index;not null" json:"cluster_id"`
	Hostname          string    `gorm:"not null" json:"hostname"`
	IP                string    `gorm:"not null" json:"ip"`
	Port              int       `gorm:"default:9000" json:"port"`
	HTTPPort          int       `gorm:"default:8123" json:"http_port"`
	ShardNum          int       `json:"shard_num"`
	ReplicaNum        int       `json:"replica_num"`
	Status            string    `gorm:"default:unknown" json:"status"` // online/offline/recovering
	CPUCores          int       `json:"cpu_cores"`
	MemoryTotalBytes  int64     `json:"memory_total_bytes"`
	DiskInfo          string    `gorm:"type:text" json:"disk_info"` // JSON
	ClickHouseVersion string    `json:"clickhouse_version"`
	OSInfo            string    `gorm:"type:text" json:"os_info"` // JSON
	LastHeartbeat     time.Time `json:"last_heartbeat"`
}
