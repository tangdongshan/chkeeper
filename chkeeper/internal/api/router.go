package api

import (
	"net/http"
	"os/exec"
	"strings"
	"time"

	webstatic "github.com/chkeeper/chkeeper"
	"github.com/chkeeper/chkeeper/internal/service"
	"github.com/chkeeper/chkeeper/pkg/logger"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

var (
	clusterSvc *service.ClusterService
	inspectSvc *service.InspectService
)

func SetupRouter() *gin.Engine {
	r := gin.New()

	// 请求日志中间件
	r.Use(requestLogger())
	r.Use(gin.Recovery())

	// CORS
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// Health
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// 日志查看 API
	r.GET("/api/v1/log", getLogTail)

	// Serve embedded frontend
	serveFrontend(r)

	// API v1
	v1 := r.Group("/api/v1")

	clusterSvc = service.NewClusterService()
	inspectSvc = service.NewInspectService()

	// 集群管理
	clusters := v1.Group("/clusters")
	{
		clusters.POST("/test", testConnection)
		clusters.POST("", createCluster)
		clusters.GET("", listClusters)
		clusters.GET("/:id", getCluster)
		clusters.DELETE("/:id", deleteCluster)
		clusters.GET("/:id/status", getClusterStatus)
		clusters.GET("/:id/topology", getClusterTopology)
		clusters.GET("/:id/nodes", getClusterNodes)

		clusters.POST("/:id/scale-out", scaleOut)
		clusters.POST("/:id/scale-up/disk", scaleUpDisk)
		clusters.POST("/:id/scale-up/memory", scaleUpMemory)
		clusters.POST("/:id/scale-up/cpu", scaleUpCPU)
		clusters.GET("/:id/scale-up/suggestions", getScaleSuggestions)

		clusters.GET("/:id/metrics", getMetrics)
		clusters.GET("/:id/metrics/disks", getDiskMetrics)
		clusters.GET("/:id/metrics/replicas", getReplicaMetrics)

		clusters.GET("/:id/queries/running", getRunningQueries)
		clusters.GET("/:id/queries/slow", getSlowQueries)
		clusters.POST("/:id/queries/:qid/kill", killQuery)
		clusters.POST("/:id/query", executeQuery)

		clusters.POST("/:id/inspect/run", runInspection)
		clusters.GET("/:id/inspect/findings", getFindings)
		clusters.GET("/:id/inspect/findings/:fid", getFindingDetail)
		clusters.PUT("/:id/inspect/findings/:fid", updateFinding)
		clusters.GET("/:id/inspect/rules", getInspectionRules)
		clusters.GET("/:id/inspect/stats", getInspectStats)

		clusters.POST("/:id/rebalance/detect", detectSkew)
		clusters.GET("/:id/rebalance/skew-report", getSkewReport)
		clusters.POST("/:id/rebalance/tasks", createRebalanceTask)
		clusters.GET("/:id/rebalance/tasks", listRebalanceTasks)
		clusters.GET("/:id/rebalance/tasks/:tid", getRebalanceTask)

		clusters.GET("/:id/workloads/tree", getWorkloadTree)
		clusters.POST("/:id/workloads", createWorkload)
		clusters.PUT("/:id/workloads/:wid", updateWorkload)
		clusters.DELETE("/:id/workloads/:wid", deleteWorkload)

		clusters.POST("/:id/backups", createBackup)
		clusters.GET("/:id/backups", listBackups)
		clusters.POST("/:id/backups/:bid/restore", restoreBackup)
		clusters.DELETE("/:id/backups/:bid", deleteBackup)

		clusters.GET("/:id/alerts/rules", listAlertRules)
		clusters.POST("/:id/alerts/rules", createAlertRule)
		clusters.GET("/:id/alerts/events", listAlertEvents)
		clusters.POST("/:id/alerts/test", testAlertNotify)

		clusters.GET("/:id/config", getConfig)
		clusters.PUT("/:id/config", updateConfig)
		clusters.GET("/:id/users", listUsers)
	}
	return r
}

// requestLogger Gin 请求日志中间件 — 记录每个请求的方法、路径、状态码、耗时
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		if raw := c.Request.URL.RawQuery; raw != "" {
			path = path + "?" + raw
		}
		c.Next()
		latency := time.Since(start)
		errs := c.Errors.String()

		logger.Infof("[%s] %s %s %d %v%s",
			c.ClientIP(), c.Request.Method, path, c.Writer.Status(), latency,
			map[bool]string{true: " | " + errs, false: ""}[errs != ""])
	}
}

// getLogTail 返回最近 N 行日志（实时调试用）
func getLogTail(c *gin.Context) {
	lines := c.DefaultQuery("lines", "100")
	logPath := logger.LogPath()
	if logPath == "" {
		c.JSON(http.StatusOK, gin.H{"data": "no log file"})
		return
	}
	out, err := exec.Command("tail", "-n", lines, logPath).CombinedOutput()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"data": "tail error: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": string(out)})
}

// serveFrontend SPA fallback
func serveFrontend(r *gin.Engine) {
	dist, err := webstatic.FS()
	if err != nil {
		return
	}
	fileServer := http.FileServer(http.FS(dist))
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		trimmed := strings.TrimPrefix(path, "/")
		if trimmed == "" {
			trimmed = "index.html"
		}
		if _, err2 := dist.Open(trimmed); err2 != nil {
			c.Request.URL.Path = "/index.html"
		}
		fileServer.ServeHTTP(c.Writer, c.Request)
	})
}
