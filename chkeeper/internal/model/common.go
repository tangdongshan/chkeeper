package model

import "time"

// RebalanceTask 均衡任务
type RebalanceTask struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	ClusterID   uint       `gorm:"index;not null" json:"cluster_id"`
	Type        string     `json:"type"`       // shard_rebalance/disk_rebalance/replica_fix/tiered_storage
	Status      string     `gorm:"default:planned" json:"status"` // planned/running/completed/failed/cancelled
	Config      string     `gorm:"type:text" json:"config"`       // JSON
	ProgressPct float64    `gorm:"default:0" json:"progress_pct"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	ErrorMsg    string     `json:"error_msg"`
	CreatedAt   time.Time  `json:"created_at"`
}

// WorkloadConfig 资源隔离配置
type WorkloadConfig struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ClusterID     uint      `gorm:"index;not null" json:"cluster_id"`
	ResourceName  string    `json:"resource_name"`
	WorkloadName  string    `json:"workload_name"`
	ParentWorkload string   `json:"parent_workload"`
	Config        string    `gorm:"type:text" json:"config"` // JSON {weight, priority, max_concurrency}
	BoundUsers    string    `gorm:"type:text" json:"bound_users"` // JSON list
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Backup 备份记录
type Backup struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	ClusterID    uint       `gorm:"index;not null" json:"cluster_id"`
	BackupName   string     `json:"backup_name"`
	Type         string     `json:"type"` // manual/scheduled
	Status       string     `gorm:"default:running" json:"status"` // running/completed/failed
	SizeBytes    int64      `json:"size_bytes"`
	Tables       string     `gorm:"type:text" json:"tables"` // JSON list
	StartedAt    time.Time  `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at"`
}

// AlertRule 告警规则
type AlertRule struct {
	ID             uint   `gorm:"primaryKey" json:"id"`
	ClusterID      uint   `gorm:"index;not null" json:"cluster_id"`
	Name           string `gorm:"not null" json:"name"`
	Metric         string `json:"metric"`
	Condition      string `json:"condition"` // gt/lt/eq/gte/lte
	Threshold      float64 `json:"threshold"`
	Severity       string `gorm:"default:warning" json:"severity"`
	NotifyChannels string `gorm:"type:text" json:"notify_channels"` // JSON
	Enabled        bool   `gorm:"default:true" json:"enabled"`
}

// AlertEvent 告警事件
type AlertEvent struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	RuleID     uint      `gorm:"index" json:"rule_id"`
	ClusterID  uint      `gorm:"index" json:"cluster_id"`
	Message    string    `json:"message"`
	Severity   string    `json:"severity"`
	FiredAt    time.Time `json:"fired_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// AuditLog 操作审计日志
type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ClusterID  uint      `gorm:"index" json:"cluster_id"`
	Operator   string    `json:"operator"`
	Action     string    `json:"action"`
	Target     string    `json:"target"`
	Detail     string    `gorm:"type:text" json:"detail"` // JSON
	Result     string    `json:"result"` // success/failed
	CreatedAt  time.Time `json:"created_at"`
}
