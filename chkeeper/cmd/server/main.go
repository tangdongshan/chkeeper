package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/chkeeper/chkeeper/internal/api"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
	"github.com/chkeeper/chkeeper/pkg/logger"
)

func main() {
	logger.Init(true)
	logger.Info("CHKeeper starting...")

	// 初始化数据库
	dbPath := os.Getenv("CHK_DB_PATH")
	if dbPath == "" {
		dbPath = "chkeeper.db"
	}
	if err := sqlite.Init(dbPath); err != nil {
		logger.Errorf("Failed to init database: %v", err)
		os.Exit(1)
	}
	logger.Info("Database initialized")

	// 初始化路由
	r := api.SetupRouter()

	// 启动 HTTP 服务
	addr := ":8080"
	if port := os.Getenv("CHK_PORT"); port != "" {
		addr = ":" + port
	}

	srv := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		logger.Infof("API server listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Errorf("Server error: %v", err)
		}
	}()

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Errorf("Server forced to shutdown: %v", err)
	}

	fmt.Println("CHKeeper stopped")
}
