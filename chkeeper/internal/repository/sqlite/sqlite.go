package sqlite

import (
	"github.com/chkeeper/chkeeper/internal/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

// Init 初始化数据库
func Init(dsn string) error {
	if dsn == "" {
		dsn = "chkeeper.db"
	}
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		return err
	}
	DB = db
	return AutoMigrate()
}

// AutoMigrate 自动迁移表结构
func AutoMigrate() error {
	return DB.AutoMigrate(
		&model.Cluster{},
		&model.Node{},
		&model.InspectionFinding{},
		&model.InspectionRule{},
		&model.RebalanceTask{},
		&model.WorkloadConfig{},
		&model.Backup{},
		&model.AlertRule{},
		&model.AlertEvent{},
		&model.AuditLog{},
	)
}

// GetDB 获取数据库实例
func GetDB() *gorm.DB {
	return DB
}
