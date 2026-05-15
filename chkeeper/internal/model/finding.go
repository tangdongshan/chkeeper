package model

import "time"

// InspectionFinding SQL 巡检发现
type InspectionFinding struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ClusterID     uint      `gorm:"index;not null" json:"cluster_id"`
	RuleID        string    `gorm:"not null;index" json:"rule_id"`
	RuleName      string    `json:"rule_name"`
	Severity      string    `gorm:"not null;index" json:"severity"` // critical/warning/info
	QueryID       string    `json:"query_id"`
	QueryText     string    `gorm:"type:text" json:"query_text"`
	User          string    `json:"user"`
	Database      string    `json:"database"`
	TableName     string    `json:"table_name"`
	FindingDetail string    `gorm:"type:text" json:"finding_detail"` // JSON
	Advice        string    `gorm:"type:text" json:"advice"`         // JSON
	Status        string    `gorm:"default:open;index" json:"status"` // open/acknowledged/resolved/ignored
	DetectedAt    time.Time `gorm:"index" json:"detected_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
}

// InspectionRule 巡检规则
type InspectionRule struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	RuleID      string    `gorm:"uniqueIndex;not null" json:"rule_id"`
	Name        string    `gorm:"not null" json:"name"`
	Severity    string    `gorm:"default:warning" json:"severity"`
	Category    string    `json:"category"` // full_scan/time_range/result_size/concurrency/no_index
	Description string    `json:"description"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	Params      string    `gorm:"type:text" json:"params"` // JSON thresholds
	IsBuiltin   bool      `gorm:"default:false" json:"is_builtin"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Advice 优化建议
type Advice struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Before       string   `json:"before"`
	After        string   `json:"after"`
	Confidence   float64  `json:"confidence"`
	Actions      []Action `json:"actions"`
}

// Action 可执行动作
type Action struct {
	Type        string `json:"type"` // sql_rewrite/index_hint/config_change
	Description string `json:"description"`
	Command     string `json:"command,omitempty"`
}
