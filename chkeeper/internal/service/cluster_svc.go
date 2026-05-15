package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/chkeeper/chkeeper/internal/chclient"
	"github.com/chkeeper/chkeeper/internal/model"
	"github.com/chkeeper/chkeeper/internal/repository/sqlite"
	"github.com/chkeeper/chkeeper/pkg/logger"
	"gorm.io/gorm"
)

type ClusterService struct{}

func NewClusterService() *ClusterService {
	return &ClusterService{}
}

type CreateClusterReq struct {
	Name        string `json:"name" binding:"required"`
	Hosts       string `json:"hosts" binding:"required"`
	User        string `json:"user"`
	Password    string `json:"password"`
	KeeperHosts string `json:"keeper_hosts"`
	DeployMode  string `json:"deploy_mode"`
}

func (s *ClusterService) RegisterCluster(req CreateClusterReq) (*model.Cluster, error) {
	hostsJSON := chclient.BuildHostsJSON(req.Hosts, req.User, req.Password)

	cluster := &model.Cluster{
		Name:        req.Name,
		Hosts:       hostsJSON,
		KeeperHosts: req.KeeperHosts,
		DeployMode:  req.DeployMode,
		Status:      "connecting",
	}

	if err := sqlite.DB.Create(cluster).Error; err != nil {
		return nil, fmt.Errorf("create cluster error: %w", err)
	}

	// 同步快速探测：ping + 版本
	clients := chclient.ParseHosts(hostsJSON)
	if len(clients) > 0 {
		ch := clients[0]
		logger.Infof("RegisterCluster: quick probe cluster %d at %s:%d", cluster.ID, ch.Host(), ch.Port())
		if err := ch.Ping(); err != nil {
			logger.Warnf("RegisterCluster: cluster %d ping failed: %v", cluster.ID, err)
			sqlite.DB.Model(cluster).Updates(map[string]interface{}{
				"status": "offline",
			})
		} else {
			ver, _ := ch.GetVersion()
			logger.Infof("RegisterCluster: cluster %d online, version=%s", cluster.ID, ver)
			sqlite.DB.Model(cluster).Updates(map[string]interface{}{
				"status":             "online",
				"clickhouse_version": ver,
			})
			// 异步获取拓扑详情
			go s.discoverTopology(cluster.ID)
		}
	} else {
		logger.Errorf("RegisterCluster: cluster %d no valid hosts parsed from: %s", cluster.ID, req.Hosts)
		sqlite.DB.Model(cluster).Update("status", "error")
	}

	// 重新读取最新状态
	sqlite.DB.First(cluster, cluster.ID)
	return cluster, nil
}

func (s *ClusterService) ListClusters() ([]model.Cluster, error) {
	var clusters []model.Cluster
	if err := sqlite.DB.Find(&clusters).Error; err != nil {
		return nil, err
	}
	return clusters, nil
}

func (s *ClusterService) GetCluster(id uint) (*model.Cluster, error) {
	var cluster model.Cluster
	if err := sqlite.DB.First(&cluster, id).Error; err != nil {
		return nil, fmt.Errorf("cluster not found: %w", err)
	}
	return &cluster, nil
}

func (s *ClusterService) DeleteCluster(id uint) error {
	return sqlite.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("cluster_id = ?", id).Delete(&model.Node{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Cluster{}, id).Error
	})
}

func (s *ClusterService) GetClusterStatus(id uint) (map[string]interface{}, error) {
	cluster, err := s.GetCluster(id)
	if err != nil {
		return nil, err
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		return nil, fmt.Errorf("no available nodes")
	}

	status := make(map[string]interface{})
	status["cluster"] = cluster

	ch := clients[0]
	if err := ch.Ping(); err != nil {
		status["status"] = "offline"
		status["error"] = err.Error()
		return status, nil
	}

	status["status"] = "online"

	// 版本
	if ver, err := ch.GetVersion(); err == nil {
		status["version"] = ver
		// 同步到数据库
		sqlite.DB.Model(cluster).Updates(map[string]interface{}{
			"status":             "online",
			"clickhouse_version": ver,
		})
	}

	// Uptime
	if uptimeRows, err := ch.Query("SELECT formatReadableTimeDelta(uptime()) as uptime"); err == nil && len(uptimeRows) > 0 {
		if u, ok := uptimeRows[0]["uptime"].(string); ok {
			status["uptime"] = u
		}
	}

	if metrics, err := ch.GetMetrics(); err == nil {
		status["metrics"] = metrics
	}
	if disks, err := ch.GetDiskInfo(); err == nil {
		status["disks"] = disks
	}
	if replicas, err := ch.GetReplicaStatus(); err == nil {
		status["replicas"] = replicas
	}

	sqlite.DB.Model(cluster).Update("status", "online")
	return status, nil
}

func (s *ClusterService) discoverTopology(clusterID uint) {
	logger.Infof("discoverTopology: starting for cluster %d", clusterID)
	var cluster model.Cluster
	if err := sqlite.DB.First(&cluster, clusterID).Error; err != nil {
		logger.Errorf("discoverTopology: cluster %d not found: %v", clusterID, err)
		return
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		logger.Errorf("discoverTopology: cluster %d has no valid hosts: %s", clusterID, cluster.Hosts)
		sqlite.DB.Model(&cluster).Update("status", "error")
		return
	}

	ch := clients[0]
	logger.Infof("discoverTopology: cluster %d connecting to %s:%d", clusterID, ch.Host(), ch.Port())
	clusterInfo, err := ch.GetClusterInfo()
	if err != nil {
		logger.Errorf("discoverTopology: cluster %d GetClusterInfo failed: %v (host=%s:%d)", clusterID, err, ch.Host(), ch.Port())
		sqlite.DB.Model(&cluster).Update("status", "offline")
		return
	}

	logger.Infof("discoverTopology: cluster %d got %d nodes from system.clusters", clusterID, len(clusterInfo))
	shardSet := make(map[int]bool)
	maxReplica := 0
	for _, row := range clusterInfo {
		shardNum, _ := row["shard_num"].(float64)
		replicaNum, _ := row["replica_num"].(float64)
		shardSet[int(shardNum)] = true
		if int(replicaNum) > maxReplica {
			maxReplica = int(replicaNum)
		}

		hostName, _ := row["host_name"].(string)
		hostAddr, _ := row["host_address"].(string)

		node := model.Node{
			ClusterID:  clusterID,
			Hostname:   hostName,
			IP:         hostAddr,
			ShardNum:   int(shardNum),
			ReplicaNum: int(replicaNum),
			Status:     "online",
		}
		sqlite.DB.Where("cluster_id = ? AND hostname = ?", clusterID, hostName).FirstOrCreate(&node)
	}

	sqlite.DB.Model(&cluster).Updates(map[string]interface{}{
		"shard_count":   len(shardSet),
		"replica_count": maxReplica,
		"status":        "online",
	})
	logger.Infof("discoverTopology: cluster %d done — shards=%d replicas=%d status=online", clusterID, len(shardSet), maxReplica)
}

func (s *ClusterService) GetTopology(id uint) (map[string]interface{}, error) {
	cluster, err := s.GetCluster(id)
	if err != nil {
		return nil, err
	}

	var nodes []model.Node
	sqlite.DB.Where("cluster_id = ?", id).Find(&nodes)

	topology := make(map[string]interface{})
	topology["cluster"] = cluster
	topology["nodes"] = nodes

	// 分片分组（返回数组，前端期望 [{shard_num: N, replicas: [...]}, ...]）
	shardsMap := make(map[int][]model.Node)
	for _, node := range nodes {
		shardsMap[node.ShardNum] = append(shardsMap[node.ShardNum], node)
	}
	shardsArr := make([]map[string]interface{}, 0, len(shardsMap))
	for shardNum, replicaNodes := range shardsMap {
		replicas := make([]map[string]interface{}, 0, len(replicaNodes))
		for _, n := range replicaNodes {
			replicas = append(replicas, map[string]interface{}{
				"host":      n.Hostname,
				"port":      9000,
				"shard_num": n.ShardNum,
				"replica_num": n.ReplicaNum,
				"is_leader": n.ReplicaNum == 1,
				"status":    n.Status,
			})
		}
		shardsArr = append(shardsArr, map[string]interface{}{
			"shard_num": shardNum,
			"replicas":  replicas,
		})
	}
	topology["shards"] = shardsArr

	return topology, nil
}

func (s *ClusterService) ScaleOut(clusterID uint, scaleType string, shardNum int, nodeIPs []string) error {
	cluster, err := s.GetCluster(clusterID)
	if err != nil {
		return err
	}

	var hosts []map[string]interface{}
	json.Unmarshal([]byte(cluster.Hosts), &hosts)

	for _, ip := range nodeIPs {
		hosts = append(hosts, map[string]interface{}{
			"host":     ip,
			"port":     8123,
			"user":     "default",
			"password": "",
		})
	}

	hostsJSON, _ := json.Marshal(hosts)
	sqlite.DB.Model(cluster).Update("hosts", string(hostsJSON))

	sqlite.DB.Create(&model.AuditLog{
		ClusterID: clusterID,
		Operator:  "system",
		Action:    "scale_out",
		Target:    fmt.Sprintf("type=%s, nodes=%v", scaleType, nodeIPs),
		Detail:    fmt.Sprintf(`{"type":"%s","shard":%d,"nodes":%v}`, scaleType, shardNum, nodeIPs),
		Result:    "success",
		CreatedAt: time.Now(),
	})

	go s.discoverTopology(clusterID)
	return nil
}

func (s *ClusterService) ScaleUp(clusterID uint, nodeID uint, resourceType string, config map[string]interface{}) error {
	cluster, err := s.GetCluster(clusterID)
	if err != nil {
		return err
	}

	clients := chclient.ParseHosts(cluster.Hosts)
	if len(clients) == 0 {
		return fmt.Errorf("no available nodes")
	}

	ch := clients[0]

	switch resourceType {
	case "memory":
		if maxMemory, ok := config["max_memory_usage"].(string); ok && maxMemory != "" {
			ch.ExecuteDDL(fmt.Sprintf("SET max_memory_usage = %s", maxMemory))
		}
	case "cpu":
		if threadPool, ok := config["max_thread_pool_size"].(string); ok && threadPool != "" {
			ch.ExecuteDDL(fmt.Sprintf("SET max_thread_pool_size = %s", threadPool))
		}
	}

	detailJSON, _ := json.Marshal(config)
	sqlite.DB.Create(&model.AuditLog{
		ClusterID: clusterID,
		Operator:  "system",
		Action:    "scale_up",
		Target:    fmt.Sprintf("node=%d,resource=%s", nodeID, resourceType),
		Detail:    string(detailJSON),
		Result:    "success",
		CreatedAt: time.Now(),
	})

	return nil
}
