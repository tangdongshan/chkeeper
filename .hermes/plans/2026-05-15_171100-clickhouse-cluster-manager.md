# ClickHouse 集群管理工具 (CHKeeper) 设计规划 V2

> **For Hermes:** Use subagent-driven-development skill to implement this plan task-by-task.

**Goal:** 构建一个全生命周期的 ClickHouse 集群运维平台，覆盖集群创建/扩容/缩容、SQL 智能巡检与优化建议、资源隔离、数据均衡、监控告警、备份恢复等全链路能力。

**Architecture:** 前后端分离架构。后端 Go 实现核心管理逻辑和 API，前端 React + TypeScript 提供管理界面，同时提供 CLI 工具。集群生命周期管理通过 SSH/Agent 执行远程命令；SQL 巡检引擎基于 AST 解析 + 规则引擎；资源隔离对接 ClickHouse 原生 Workload Scheduling；数据均衡基于 system.parts 分析 + ALTER PARTITION MOVE。

**Tech Stack:** Go (后端) + React/TypeScript/Ant Design (前端) + Cobra (CLI) + SQLite (元数据存储) + Docker Compose (部署) + ClickHouse AST (SQL 审计)

---

## 一、现有项目分析 & 差异定位

| 项目 | Stars | 技术栈 | 核心功能 | 不足 |
|------|-------|--------|----------|------|
| **HouseWatch** (PostHog) | 618 | Django+React | 监控、备份、查询分析 | 功能有限，2年未更新，专注监控 |
| **ckman** (housepower) | 479 | Go+Vue | 部署、配置、监控、升级 | UI 较旧，部署流程复杂，社区活跃度下降 |
| **clickhouse-backup** (Altinity) | 1.6k | Go | 备份恢复到对象存储 | 仅做备份，无管理功能 |
| **chproxy** (ContentSquare) | 1.5k | Go | 代理、负载均衡、限速 | 仅代理层，无管理界面 |
| **Tabix** | 2k+ | Node.js | Web SQL 查询客户端 | 仅查询客户端，无管理能力 |

### 市场空白 — 没有任何开源工具同时覆盖以下能力

1. **集群全生命周期** — 从创建到扩容到缩容，零工具覆盖
2. **SQL 智能巡检** — 主动发现全表扫描/时间跨度过大等高危 SQL，零工具覆盖
3. **SQL 优化建议** — 不仅发现还给出怎么改，零工具覆盖
4. **资源隔离** — 利用 ClickHouse 原生 Workload Scheduling 可视化配置，零工具覆盖
5. **数据均衡** — 跨分片/跨磁盘的 Part 重分布，零工具覆盖

### 我们的核心差异

1. **全生命周期** — 注册 -> 部署 -> 扩容 -> 缩容 -> 销毁，一站式
2. **SQL 智能巡检** — 规则引擎 + AST 分析，主动发现高危 SQL 并给出优化建议
3. **资源隔离** — 可视化 Workload 树 + CREATE RESOURCE/WORKLOAD 管理
4. **数据均衡** — 识别 Part 分布偏斜 + 自动/手动重平衡
5. **一体化** — 以上全部在一个平台，而非 N 个碎片工具

---

## 二、功能模块设计（完整版）

### 功能全景图

```
┌──────────────────────────────────────────────────────────────────────┐
│                         CHKeeper 全景                                │
├────────────┬────────────┬────────────┬──────────────┬───────────────┤
│ 集群生命周期 │  SQL智能巡检  │   资源隔离   │   数据均衡    │  监控告警     │
├────────────┼────────────┼────────────┼──────────────┼───────────────┤
│ 创建集群    │ 全表扫描检测  │ Workload树  │ 分片偏斜检测  │ 实时指标      │
│ 添加节点    │ 时间跨度检测  │ Resource配额│ 磁盘偏斜检测  │ 历史趋势      │
│ 扩容磁盘    │ 大结果集检测  │ IO调度权重  │ Part重分布   │ 磁盘/CPU     │
│ 扩容内存/CPU│ 高并发检测   │ 内存隔离    │ 副本均衡检查  │ 副本健康      │
│ 缩容节点    │ 无索引扫描   │ 查询限额    │ 均衡任务管理  │ 告警通知      │
│ 集群销毁    │ 优化建议生成  │ 可视化配置  │ 均衡进度跟踪  │ 连接池监控    │
├────────────┼────────────┼────────────┼──────────────┼───────────────┤
│  查询管理   │  备份恢复    │  配置管理   │  Keeper管理  │  审计日志     │
├────────────┼────────────┼────────────┼──────────────┼───────────────┤
│ 慢查询Top  │ 手动/定时备份 │ XML热更新   │ ZK状态监控   │ 操作审计      │
│ SQL编辑器  │ 备份策略     │ 用户/角色   │ 节点健康     │ 变更记录      │
│ 查询Kill   │ 恢复验证     │ 配置对比    │ 4lw.cmd管理  │ SQL审计      │
│ 查询日志   │ 跨集群恢复   │ Settings    │ 快照管理     │ 权限审计      │
└────────────┴────────────┴────────────┴──────────────┴───────────────┘
```

### P0 核心功能（MVP）

| 模块 | 功能 | 优先级 |
|------|------|--------|
| 集群生命周期 | 注册/导入已有集群、添加新节点（水平扩容）、磁盘扩容、CPU/内存扩容 | P0 |
| SQL 智能巡检 | 全表扫描检测、时间跨度过大检测、大结果集检测、优化建议生成 | P0 |
| 监控告警 | 实时指标、历史趋势、磁盘/CPU/内存、告警通知 | P0 |
| 查询管理 | 慢查询、运行中查询 Kill、SQL 编辑器 | P0 |

### P1 增强功能

| 模块 | 功能 | 优先级 |
|------|------|--------|
| 资源隔离 | Workload 树可视化、CREATE RESOURCE/WORKLOAD、IO 调度、查询限额 | P1 |
| 数据均衡 | 分片偏斜检测、磁盘偏斜检测、Part 重分布、均衡进度跟踪 | P1 |
| 备份恢复 | 手动/定时备份、恢复、跨集群恢复 | P1 |
| 配置管理 | XML 热更新、用户角色、Settings 管理 | P1 |

### P2 高级功能

| 模块 | 功能 | 优先级 |
|------|------|--------|
| Keeper 管理 | ZK 状态监控、4lw.cmd 管理、快照管理 | P2 |
| 审计日志 | 操作审计、SQL 审计、变更记录、权限审计 | P2 |
| K8s Operator | Kubernetes 集群自动扩缩容 | P2 |
| 多集群管理 | 统一 Dashboard、跨集群对比 | P2 |

---

## 三、核心模块详细设计

### 模块 A：集群全生命周期管理

#### A1. 创建/添加 ClickHouse 集群

**场景：** 从零部署一套新的 ClickHouse 集群，或导入已有集群。

```
创建集群流程：
1. 用户填写集群配置（节点数、分片数、副本数、CK版本）
2. 生成配置文件（config.xml / users.xml / Keeper配置）
3. 通过 SSH 在目标机器上执行安装
4. 启动 ClickHouse + Keeper 服务
5. 验证集群状态（system.clusters / system.replicas）
6. 注册到 CHKeeper 管理平面

添加已有集群：
1. 用户输入已有节点连接信息
2. 自动发现集群拓扑（system.clusters）
3. 采集节点配置和版本信息
4. 注册到管理平面
```

**配置模板生成：**

```xml
<!-- 自动生成的 config.xml 模板 -->
<clickhouse>
    <cluster_name>${CLUSTER_NAME}</cluster_name>
    <shard_num>${SHARD_NUM}</shard_num>
    <replica_num>${REPLICA_NUM}</replica_num>
    
    <remote_servers>
        <${CLUSTER_NAME}>
            <!-- 按 shard/replica 自动生成 -->
        </${CLUSTER_NAME}>
    </remote_servers>
    
    <zookeeper>
        <node><host>${KEEPER_HOST}</host><port>9181</port></node>
    </zookeeper>
    
    <macros>
        <cluster>${CLUSTER_NAME}</cluster>
        <shard>${SHARD_NUM}</shard>
        <replica>${REPLICA}</replica>
    </macros>
</clickhouse>
```

#### A2. 水平扩容（添加节点）

```
扩容分片流程（增加新分片）：
1. 用户选择集群 -> 指定扩容类型（加分片/加副本）
2. 输入新节点 SSH 连接信息
3. 生成新节点配置（macros, remote_servers 更新）
4. 在新节点安装 + 启动 ClickHouse
5. 滚动更新现有节点的 remote_servers 配置（SYSTEM RELOAD CONFIG）
6. 可选：触发数据均衡（将现有 Part 迁移到新分片）
7. 验证 system.clusters 包含新节点

扩容副本流程（为已有分片增加副本）：
1. 选定目标分片
2. 部署新节点
3. ReplicatedMergeTree 自动从已有副本同步数据
4. 监控同步进度（system.replicas -> absolute_delay）
5. 同步完成后标记副本就绪
```

#### A3. 垂直扩容（磁盘/内存/CPU）

```
垂直扩容方案：

【磁盘扩容】
1. 识别磁盘瓶颈（system.disks -> free_space < threshold）
2. 两种方案：
   a. 添加新磁盘（需要修改 storage_configuration）
   b. 扩展现有磁盘（云盘扩容/本地挂载新盘）
3. 方案 a 流程：
   - 修改 config.xml 添加 <disks><new_disk>...</new_disk></disks>
   - 配置 storage_policies 将冷数据迁移到新盘
   - SYSTEM RELOAD CONFIG
   - 可选：ALTER TABLE ... MOVE PARTITION TO DISK 'new_disk'
4. 方案 b 流程：
   - 在 OS 层面扩展磁盘
   - ClickHouse 自动识别扩展后的空间

【内存扩容】
1. 修改 OS 层面内存配置（cgroup / 虚拟机规格）
2. 调整 ClickHouse 相关参数：
   - max_memory_usage
   - max_memory_usage_for_all_queries
   - memory_overcommit_ratio
3. SYSTEM RELOAD CONFIG

【CPU 扩容】
1. 物理层面增加 CPU 核数
2. 调整 ClickHouse 线程池参数：
   - max_thread_pool_size
   - background_pool_size
   - background_buffer_flush_schedule_pool_size
3. SYSTEM RELOAD CONFIG
```

**垂直扩容检测与建议：**

```sql
-- 检测磁盘瓶颈
SELECT 
    name, path, 
    formatReadableSize(free_space) as free,
    formatReadableSize(total_space) as total,
    round(free_space / total_space * 100, 2) as free_pct
FROM system.disks
WHERE free_space / total_space < 0.15  -- 剩余不足15%

-- 检测内存瓶颈
SELECT 
    metric, value
FROM system.asynchronous_metrics
WHERE metric IN ('jemalloc.resident', 'MemoryTracking', 'OSMemoryFree')
    
-- 检测 CPU 瓶颈
SELECT 
    metric, value
FROM system.asynchronous_metrics  
WHERE metric IN ('OSUserTime', 'OSSystemTime', 'OSThreadRunQueue')
```

---

### 模块 B：SQL 智能巡检

这是本工具最核心的差异化功能。市面上无任何开源工具能做到主动巡检发现高危 SQL 并给出优化建议。

#### B1. 巡检规则引擎

```go
// 巡检规则定义
type InspectionRule struct {
    ID          string
    Name        string
    Severity    string   // critical / warning / info
    Category    string   // full_scan / time_range / result_size / concurrency / no_index
    Description string
    Detector    func(query QueryLog) *Finding
    Advisor     func(finding *Finding) *Advice
}

// SQL 巡检引擎
type SQLInspector struct {
    rules     []InspectionRule
    chClient  *chclient.Client
    llmClient *LLMClient  // 可选：接入 LLM 生成优化建议
}
```

#### B2. 内置巡检规则

| 规则ID | 规则名称 | 严重级别 | 检测逻辑 | 优化建议模板 |
|--------|---------|---------|---------|------------|
| R001 | 全表扫描 | Critical | read_rows / total_rows > 0.8 且无 WHERE 或 WHERE 恒真 | 添加分区过滤、添加索引、使用 PREWHERE |
| R002 | 时间跨度过大 | Critical | 查询涉及分区数 > 阈值(默认30)，但业务只需最近N天 | 添加日期范围过滤、利用分区裁剪 |
| R003 | 大结果集 | Warning | result_rows > 100万 且非 INSERT | 添加 LIMIT、聚合下推、使用 MATERIALIZE VIEW |
| R004 | 高内存查询 | Critical | memory_usage > 阈值(默认10GB) | 减少中间结果、使用 GROUP BY 优化、增加内存配额 |
| R005 | 慢查询 | Warning | query_duration > 阈值(默认60s) | 分析 EXPLAIN、优化 JOIN 顺序、避免子查询 |
| R006 | 无索引扫描 | Critical | 有二级索引但查询未使用 | 检查 WHERE 条件是否匹配索引定义 |
| R007 | 笛卡尔积 | Critical | JOIN 无 ON 条件或 ON 条件为恒真 | 添加 JOIN KEY、使用 IN 替代 CROSS JOIN |
| R008 | 过多并发 | Warning | 同一用户并发查询 > 阈值 | 设置 max_concurrent_queries、使用 Workload 隔离 |
| R009 | ORDER BY 无 LIMIT | Warning | 有 ORDER BY 无 LIMIT | 添加 LIMIT、使用 ORDER BY + LIMIT n BY |
| R010 | 不当使用 SELECT * | Info | SELECT * 且列数 > 50 | 指定需要的列、使用列裁剪 |
| R011 | 大 IN 列表 | Warning | IN 列表元素 > 10000 | 使用 JOIN 替代、将列表写入临时表 |
| R012 | 未使用 PREWHERE | Info | 查询有 WHERE 且表引擎支持 PREWHERE | 将过滤性强的条件放入 PREWHERE |

#### B3. 巡检数据源

```sql
-- 巡检核心查询：分析 query_log
SELECT 
    query_id,
    query,
    query_start_time,
    query_duration_ms,
    read_rows,
    read_bytes,
    result_rows,
    result_bytes,
    memory_usage,
    tables,
    databases,
    user,
    thread_ids,
    ProfileEvents['SelectedParts'] as selected_parts,
    ProfileEvents['SelectedMarks'] as selected_marks,
    ProfileEvents['FileOpen'] as file_open,
    Settings['max_memory_usage'] as max_memory,
    exception_code,
    stack_trace
FROM system.query_log
WHERE type = 'QueryFinish'
  AND event_date >= today() - 1
  AND query_kind = 'Select'
ORDER BY query_duration_ms DESC
LIMIT 500

-- 检测全表扫描
SELECT 
    query_id, query, read_rows, 
    (SELECT total_rows FROM system.parts 
     WHERE database = q.database AND table = q.table 
       AND active AND partition = 'all' LIMIT 1) as approx_total_rows
FROM system.query_log q
WHERE type = 'QueryFinish'
  AND query_kind = 'Select'
  AND read_rows > 1000000  -- 超过100万行
```

#### B4. 优化建议生成

**模式 1：规则引擎（确定性建议，快速）**

```go
// 优化建议结构
type Advice struct {
    RuleID      string
    Confidence  float64  // 0-1
    Title       string
    Description string
    Before      string   // 原 SQL
    After       string   // 建议改写的 SQL
    Actions     []Action // 可执行的修复动作
}

// 示例：全表扫描优化建议
func FullScanAdvisor(finding *Finding) *Advice {
    query := finding.Query
    
    // 分析表结构，获取分区键
    partitionKey := getPartitionKey(query.Database, query.Table)
    
    // 分析可用的二级索引
    indexes := getTableIndexes(query.Database, query.Table)
    
    advice := &Advice{
        Title:       "检测到全表扫描",
        Description: fmt.Sprintf("查询扫描了 %.2f%% 的数据（%d/%d 行），建议添加过滤条件",
            finding.ScanRatio*100, finding.ReadRows, finding.TotalRows),
    }
    
    // 生成改写建议
    if partitionKey != "" {
        advice.After = addTimeFilter(query.SQL, partitionKey, "7d")
        advice.Actions = append(advice.Actions, Action{
            Type: "sql_rewrite",
            Desc: fmt.Sprintf("建议添加分区过滤: WHERE %s >= today() - 7", partitionKey),
        })
    }
    
    if len(indexes) > 0 {
        advice.Actions = append(advice.Actions, Action{
            Type: "index_hint",
            Desc: fmt.Sprintf("表上有 %d 个二级索引，检查 WHERE 条件是否可以利用", len(indexes)),
        })
    }
    
    return advice
}
```

**模式 2：LLM 增强（智能分析，深度建议）**

```
当规则引擎的确定性建议不够时，可选接入 LLM 进行深度分析：

输入 Prompt:
---
你是一个 ClickHouse SQL 优化专家。请分析以下查询并给出优化建议：

表结构: {CREATE TABLE DDL}
查询 SQL: {query}
执行统计: 扫描 {read_rows} 行, 耗时 {duration_ms}ms, 内存 {memory_usage}MB
集群配置: {cluster_config}

当前问题: {finding_description}

请给出：
1. 问题根因分析
2. 具体的 SQL 改写建议（给出改写前后对比）
3. 是否需要调整表结构（分区键、索引、排序键建议）
4. 是否需要调整集群配置
---

输出: 结构化的优化建议
```

#### B5. 巡检任务调度

```
巡检模式：
1. 实时巡检 — 持续监控 system.processes，即时告警
2. 定时巡检 — 每天/每小时分析 query_log，批量发现
3. 手动巡检 — 用户触发，指定时间范围

巡检报告：
- 日报：高危 SQL Top 10 + 优化建议 + 趋势对比
- 周报：重复高危 SQL 追踪 + 优化效果验证
- 告警：Critical 级别 SQL 实时推送到钉钉/飞书
```

---

### 模块 C：资源隔离

基于 ClickHouse 原生 Workload Scheduling（v23.11+）实现可视化资源隔离管理。

#### C1. Workload 树可视化

```
ClickHouse Workload Scheduling 层次结构：

                    ┌─────────┐
                    │   /     │  (root - 共享资源池)
                    └────┬────┘
                         │ max_concurrency=100
                  ┌──────┴──────┐
                  │    fair     │  (公平调度)
                  └──┬──────┬───┘
                 75% │      │ 25%
              ┌──────▼──┐ ┌─▼───────┐
              │  prod   │ │  dev    │
              │workload │ │workload │
              └─────────┘ └─────────┘
              
对应DDL:
CREATE WORKLOAD prod SETTINGS max_concurrency=75, priority=0
CREATE WORKLOAD dev  SETTINGS max_concurrency=25, priority=10

CREATE RESOURCE all_io (READ ANY DISK, WRITE ANY DISK)
CREATE WORKLOAD prod IN all_io SETTINGS weight=75
CREATE WORKLOAD dev  IN all_io SETTINGS weight=25
```

#### C2. 资源隔离管理界面

```
功能：
1. Workload 树可视化（拖拽调整权重/priority）
2. Resource 管理（CREATE/ALTER/DROP RESOURCE）
3. Workload 管理（CREATE/ALTER/DROP WORKLOAD）
4. 用户绑定（将用户绑定到特定 workload）
5. 实时监控各 Workload 的资源使用情况
6. 预设模板（OLAP/ETL/Ad-hoc 三种典型 workload 模板）

API:
POST /api/v1/clusters/:id/resources              -- 创建资源
GET  /api/v1/clusters/:id/resources              -- 资源列表
GET  /api/v1/clusters/:id/resources/:rid/workload-tree -- Workload 树
POST /api/v1/clusters/:id/workloads              -- 创建 Workload
PUT  /api/v1/clusters/:id/workloads/:wid         -- 修改 Workload
DELETE /api/v1/clusters/:id/workloads/:wid       -- 删除 Workload
POST /api/v1/clusters/:id/workloads/:wid/bind-user -- 绑定用户
GET  /api/v1/clusters/:id/workloads/:wid/stats   -- 实时使用统计
```

#### C3. 资源隔离预设模板

```yaml
# OLAP 分析模板（保证分析查询不互相干扰）
templates:
  olap_isolation:
    description: "OLAP 分析资源隔离"
    resources:
      - name: all_io
        type: disk_io
        scope: ANY DISK
    workloads:
      - name: realtime_analytics
        weight: 50
        priority: 0
        max_concurrency: 20
        description: "实时看板查询"
      - name: batch_analytics
        weight: 30
        priority: 5
        max_concurrency: 10
        description: "离线批分析"
      - name: adhoc_query
        weight: 20
        priority: 10
        max_concurrency: 5
        description: "Ad-hoc 临时查询"
        
  # ETL 隔离模板（写入不阻塞读取）
  etl_isolation:
    resources:
      - name: write_io
        type: disk_io
        scope: WRITE ANY DISK
      - name: read_io
        type: disk_io
        scope: READ ANY DISK
    workloads:
      - name: etl_write
        resource: write_io
        weight: 40
        max_concurrency: 5
      - name: olap_read
        resource: read_io
        weight: 60
        max_concurrency: 50
      - name: merge_background
        resource: write_io
        weight: 30
        max_concurrency: 3
```

---

### 模块 D：数据均衡

#### D1. 偏斜检测

```sql
-- 分片间数据偏斜检测
SELECT 
    cluster,
    shard_num,
    shard_weight,
    count() as replica_count,
    sum(rows) as total_rows,
    formatReadableSize(sum(bytes_on_disk)) as total_size,
    -- 计算偏斜度
    round((sum(rows) - avgOver(sum(rows)) OVER ()) / avgOver(sum(rows)) OVER () * 100, 2) as skew_pct
FROM clusterAllReplicas('{cluster}', system.parts)
WHERE active AND database != 'system'
GROUP BY cluster, shard_num, shard_weight
ORDER BY total_rows DESC

-- 磁盘间数据偏斜检测
SELECT 
    database, table,
    disk_name,
    count() as part_count,
    sum(rows) as total_rows,
    formatReadableSize(sum(bytes_on_disk)) as total_size
FROM system.parts
WHERE active
GROUP BY database, table, disk_name
ORDER BY database, table, total_size DESC

-- 副本延迟检测
SELECT 
    database, table,
    is_leader,
    absolute_delay,
    relative_delay,
    is_readonly,
    zookeeper_path
FROM clusterAllReplicas('{cluster}', system.replicas)
WHERE absolute_delay > 300  -- 延迟超过5分钟
```

#### D2. 均衡策略

```
均衡类型：

1. 分片间均衡（数据从一个分片迁移到另一个）
   - 场景：新增分片后数据偏斜
   - 实现：ALTER TABLE ... PARTITION ... MOVE TO SHARD（需要自定义工具）
   - 注意：ClickHouse 原生不直接支持跨分片迁移
         需要通过 INSERT INTO SELECT + DROP PARTITION 实现

2. 磁盘间均衡（同一节点内数据在不同磁盘间迁移）
   - 场景：新挂载磁盘、TTL 策略调整
   - 实现：ALTER TABLE ... MOVE PARTITION|PART TO DISK 'disk_name'
   - 原生支持，操作简单

3. 副本间均衡（修复副本延迟）
   - 场景：某个副本数据落后
   - 实现：TRUNCATE + 自动恢复 / SYSTEM RESTORE REPLICA
   - 注意：需要评估恢复时间

4. 冷热数据分层
   - 场景：SSD 存热数据，HDD/S3 存冷数据
   - 实现：ALTER TABLE ... MODIFY TTL ... TO DISK 'cold_disk'
   - 通过 storage_policy 的 multiple volumes 自动迁移
```

#### D3. 均衡任务管理

```
均衡任务生命周期：
1. 检测偏斜 -> 生成均衡建议
2. 用户确认 -> 创建均衡任务
3. 执行迁移 -> 跟踪进度
4. 完成验证 -> 更新状态

API:
POST /api/v1/clusters/:id/rebalance/detect     -- 触发偏斜检测
GET  /api/v1/clusters/:id/rebalance/suggestions -- 均衡建议列表
POST /api/v1/clusters/:id/rebalance/tasks       -- 创建均衡任务
GET  /api/v1/clusters/:id/rebalance/tasks       -- 任务列表
GET  /api/v1/clusters/:id/rebalance/tasks/:tid  -- 任务详情/进度
POST /api/v1/clusters/:id/rebalance/tasks/:tid/cancel -- 取消任务
POST /api/v1/clusters/:id/rebalance/tasks/:tid/rollback -- 回滚

均衡进度跟踪：
- 通过 system.mutations 跟踪 MUTATION 任务进度
- 通过 system.parts 变化验证迁移结果
- 均衡前后数据 checksum 校验
```

---

## 四、技术架构

### 整体架构图

```
                    ┌──────────────────────┐
                    │       Web UI         │
                    │  React + AntD Pro    │
                    │      :3000           │
                    └──────────┬───────────┘
                               │
                    ┌──────────▼───────────┐
                    │     API Server       │
                    │     Go + Gin         │
                    │      :8080           │
                    └──┬───┬───┬───┬───┬───┘
                       │   │   │   │   │
              ┌────────▼┐  │   │   │   ┌▼────────┐
              │ClickHouse│  │   │   │   │ SQLite  │
              │HTTP Client│ │   │   │   │(元数据)  │
              └─────────┘  │   │   │   └─────────┘
                     ┌─────▼┐ │   │ ┌─▼──────┐
                     │Keeper│ │   │ │SSH/Agent│
                     │Client│ │   │ │远程执行  │
                     └──────┘ │   │ └────────┘
                        ┌─────▼┐ ┌▼──────────┐
                        │规则引擎│ │Workload   │
                        │SQL巡检│ │Scheduling │
                        └──────┘ │Manager    │
                                 └───────────┘
                    
              ┌──────────────────────────────┐
              │        CLI (Cobra)           │
              │  chk cluster create          │
              │  chk inspect run             │
              │  chk workload tree           │
              │  chk rebalance detect        │
              │  chk scale-out add-node      │
              │  chk scale-up disk           │
              └──────────────────────────────┘
```

### 后端技术选型

| 组件 | 选型 | 理由 |
|------|------|------|
| Web 框架 | Gin | Go 生态最流行，性能好 |
| CLI 框架 | Cobra | 标准选择，kubectl 同款 |
| HTTP Client | resty | ClickHouse HTTP 接口调用 |
| SSH 远程执行 | melanomys/gluttony | 集群部署/扩容执行远程命令 |
| Keeper 客户端 | go-zookeeper | ZooKeeper/Keeper 协议 |
| SQL 解析 | xwb1989/sqlparser | Go SQL AST 解析（巡检规则） |
| 定时任务 | robfig/cron | 巡检/备份调度 |
| 配置管理 | Viper | 多格式配置支持 |
| 日志 | zap | 高性能结构化日志 |
| 数据库 | SQLite + GORM | 元数据存储，零依赖部署 |
| 模板引擎 | text/template | 配置文件生成 |

### 前端技术选型

| 组件 | 选型 | 理由 |
|------|------|------|
| 框架 | React 18 + TypeScript | 生态成熟 |
| UI 库 | Ant Design Pro | 企业级管理后台标准 |
| 图表 | @ant-design/charts (ECharts) | ClickHouse 指标可视化 |
| 拓扑图 | ReactFlow | 集群拓扑 + Workload 树可视化 |
| SQL 编辑器 | Monaco Editor | SQL 编写 + EXPLAIN |
| Diff 视图 | react-diff-viewer | 配置对比 |
| 状态管理 | SWR | 数据请求缓存 |
| 构建工具 | Vite | 快速开发体验 |

---

## 五、数据模型设计

### ClickHouse 关键 system 表（只读查询）

```sql
-- 集群信息
SELECT * FROM system.clusters
-- 节点指标
SELECT * FROM system.metrics
SELECT * FROM system.events  
SELECT * FROM system.asynchronous_metrics
-- 副本状态
SELECT * FROM system.replicas
-- 查询日志（SQL 巡检核心数据源）
SELECT * FROM system.query_log
SELECT * FROM system.processes           -- 运行中查询
SELECT * FROM system.query_thread_log    -- 线程级查询日志
-- 磁盘信息
SELECT * FROM system.disks
SELECT * FROM system.parts
-- 资源隔离（Workload Scheduling）
SELECT * FROM system.resources           -- 可用资源
SELECT * FROM system.workloads           -- Workload 层次
SELECT * FROM system.scheduler           -- 调度节点状态
-- 配置
SELECT * FROM system.settings
SELECT * FROM system.config_differences   -- 配置差异
-- Keeper 状态
SELECT * FROM system.zookeeper
-- MERGE/MUTATION
SELECT * FROM system.mutations
SELECT * FROM system.merges
```

### 本地 SQLite 元数据（管理状态）

```sql
-- 集群注册
CREATE TABLE clusters (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    hosts TEXT NOT NULL,           -- JSON [{host,port,user,password,ssh_user,ssh_key}]
    keeper_hosts TEXT,             -- JSON [{host,port}]
    clickhouse_version TEXT,
    cluster_config TEXT,           -- JSON {shards,replicas,topology}
    created_at DATETIME,
    updated_at DATETIME
);

-- 节点信息（自动发现）
CREATE TABLE nodes (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    hostname TEXT NOT NULL,
    ip TEXT NOT NULL,
    port INTEGER DEFAULT 9000,
    http_port INTEGER DEFAULT 8123,
    shard_num INTEGER,
    replica_num INTEGER,
    status TEXT DEFAULT 'unknown',  -- online / offline / recovering
    cpu_cores INTEGER,
    memory_total_bytes INTEGER,
    disk_info TEXT,                 -- JSON [{name,path,total,free}]
    clickhouse_version TEXT,
    os_info TEXT,                   -- JSON
    last_heartbeat DATETIME,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id),
    UNIQUE(cluster_id, hostname)
);

-- 备份记录
CREATE TABLE backups (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    backup_name TEXT,
    type TEXT,                     -- manual / scheduled
    status TEXT,                   -- running / completed / failed
    size_bytes INTEGER,
    tables TEXT,                   -- JSON list of backed up tables
    started_at DATETIME,
    completed_at DATETIME,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- SQL 巡检记录
CREATE TABLE inspection_findings (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    rule_id TEXT NOT NULL,
    severity TEXT NOT NULL,        -- critical / warning / info
    query_id TEXT,
    query_text TEXT,
    user TEXT,
    database TEXT,
    table_name TEXT,
    finding_detail TEXT,           -- JSON {scan_ratio, duration, memory...}
    advice TEXT,                   -- JSON {title, description, before, after, actions}
    status TEXT DEFAULT 'open',    -- open / acknowledged / resolved / ignored
    detected_at DATETIME,
    resolved_at DATETIME,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- 巡检规则（用户可自定义）
CREATE TABLE inspection_rules (
    id INTEGER PRIMARY KEY,
    rule_id TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    severity TEXT DEFAULT 'warning',
    category TEXT,                 -- full_scan / time_range / result_size / concurrency / no_index
    description TEXT,
    enabled BOOLEAN DEFAULT true,
    params TEXT,                   -- JSON {threshold, ...}
    is_builtin BOOLEAN DEFAULT false,
    created_at DATETIME,
    updated_at DATETIME
);

-- 均衡任务
CREATE TABLE rebalance_tasks (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    type TEXT,                     -- shard_rebalance / disk_rebalance / replica_fix / tiered_storage
    status TEXT,                   -- planned / running / completed / failed / cancelled
    config TEXT,                   -- JSON {source, target, partitions, strategy}
    progress_pct REAL DEFAULT 0,
    started_at DATETIME,
    completed_at DATETIME,
    error_msg TEXT,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- Workload 配置
CREATE TABLE workload_configs (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    resource_name TEXT,
    workload_name TEXT,
    parent_workload TEXT,
    config TEXT,                   -- JSON {weight, priority, max_concurrency, ...}
    bound_users TEXT,              -- JSON list
    created_at DATETIME,
    updated_at DATETIME,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- 告警规则
CREATE TABLE alert_rules (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    name TEXT NOT NULL,
    metric TEXT,
    condition TEXT,
    threshold REAL,
    severity TEXT DEFAULT 'warning',
    notify_channels TEXT,          -- JSON [{type, webhook_url}]
    enabled BOOLEAN DEFAULT true,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- 定时任务
CREATE TABLE scheduled_jobs (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    job_type TEXT,                 -- backup / inspect / rebalance_check / metrics_collect
    cron_expr TEXT,
    enabled BOOLEAN DEFAULT true,
    last_run DATETIME,
    last_result TEXT,              -- JSON
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);

-- 操作审计日志
CREATE TABLE audit_logs (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    operator TEXT,                 -- user or system
    action TEXT,                   -- scale_out / scale_up / config_change / backup / ...
    target TEXT,                   -- 操作对象
    detail TEXT,                   -- JSON
    result TEXT,                   -- success / failed
    created_at DATETIME
);

-- SSH 凭据（加密存储）
CREATE TABLE ssh_credentials (
    id INTEGER PRIMARY KEY,
    cluster_id INTEGER,
    host TEXT,
    user TEXT,
    auth_type TEXT,                -- password / key
    auth_data TEXT,                -- AES-256 加密
    FOREIGN KEY (cluster_id) REFERENCES clusters(id)
);
```

---

## 六、API 设计（完整版）

### 集群生命周期

```
# 集群管理
POST   /api/v1/clusters                        -- 注册/创建集群
  body: {name, hosts, keeper_hosts, deploy_mode:"import"|"create"}
POST   /api/v1/clusters/deploy                  -- 从零部署新集群
  body: {name, shard_count, replica_count, version, nodes:[{ip,ssh_user,ssh_key}], keeper_nodes:[...]}
GET    /api/v1/clusters                         -- 集群列表
GET    /api/v1/clusters/:id                     -- 集群详情
DELETE /api/v1/clusters/:id                     -- 删除/销毁集群
GET    /api/v1/clusters/:id/topology            -- 集群拓扑
GET    /api/v1/clusters/:id/status              -- 在线状态

# 节点管理
GET    /api/v1/clusters/:id/nodes               -- 节点列表
GET    /api/v1/clusters/:id/nodes/:nid          -- 节点详情

# 水平扩容
POST   /api/v1/clusters/:id/scale-out           -- 添加节点
  body: {type:"shard"|"replica", target_shard:N, nodes:[{ip,ssh_user,ssh_key}]}
GET    /api/v1/clusters/:id/scale-out/tasks/:tid -- 扩容进度

# 垂直扩容
GET    /api/v1/clusters/:id/scale-up/suggestions -- 扩容建议（基于资源使用分析）
POST   /api/v1/clusters/:id/scale-up/disk       -- 磁盘扩容
  body: {node_id, action:"add_disk"|"expand_disk", config:{...}}
POST   /api/v1/clusters/:id/scale-up/memory     -- 内存扩容
  body: {node_id, new_total_bytes, settings:{max_memory_usage:...}}
POST   /api/v1/clusters/:id/scale-up/cpu        -- CPU 扩容
  body: {node_id, settings:{max_thread_pool_size:...}}
```

### SQL 智能巡检

```
# 巡检管理
POST   /api/v1/clusters/:id/inspect/run         -- 执行巡检
  body: {mode:"realtime"|"daily"|"manual", time_range:{start,end}}
GET    /api/v1/clusters/:id/inspect/findings     -- 巡检发现列表
  query: ?severity=critical&wanted_status=open&rule_id=R001&limit=50
GET    /api/v1/clusters/:id/inspect/findings/:fid -- 巡检详情+优化建议
PUT    /api/v1/clusters/:id/inspect/findings/:fid -- 更新状态(acknowledge/resolve/ignore)
GET    /api/v1/clusters/:id/inspect/stats        -- 巡检统计（按规则/严重级别/趋势）

# 巡检规则
GET    /api/v1/clusters/:id/inspect/rules        -- 规则列表
POST   /api/v1/clusters/:id/inspect/rules        -- 创建自定义规则
PUT    /api/v1/clusters/:id/inspect/rules/:rid    -- 修改规则
DELETE /api/v1/clusters/:id/inspect/rules/:rid    -- 删除规则

# 巡检报告
GET    /api/v1/clusters/:id/inspect/report/daily  -- 日报
GET    /api/v1/clusters/:id/inspect/report/weekly -- 周报
```

### 资源隔离

```
# Resource 管理
POST   /api/v1/clusters/:id/resources            -- 创建 Resource
GET    /api/v1/clusters/:id/resources            -- Resource 列表
GET    /api/v1/clusters/:id/resources/:rid        -- Resource 详情
DELETE /api/v1/clusters/:id/resources/:rid        -- 删除 Resource

# Workload 管理
GET    /api/v1/clusters/:id/workloads/tree       -- Workload 树
POST   /api/v1/clusters/:id/workloads            -- 创建 Workload
  body: {name, resource_name, parent, weight, priority, max_concurrency}
PUT    /api/v1/clusters/:id/workloads/:wid        -- 修改 Workload
DELETE /api/v1/clusters/:id/workloads/:wid        -- 删除 Workload
POST   /api/v1/clusters/:id/workloads/:wid/bind-user -- 绑定用户
GET    /api/v1/clusters/:id/workloads/:wid/stats  -- 实时统计

# 模板
GET    /api/v1/workload-templates                 -- 模板列表
POST   /api/v1/clusters/:id/workloads/apply-template -- 应用模板
```

### 数据均衡

```
# 偏斜检测
POST   /api/v1/clusters/:id/rebalance/detect     -- 触发检测
GET    /api/v1/clusters/:id/rebalance/skew-report -- 偏斜报告

# 均衡任务
GET    /api/v1/clusters/:id/rebalance/suggestions -- 均衡建议
POST   /api/v1/clusters/:id/rebalance/tasks       -- 创建均衡任务
  body: {type, source, target, partitions:[...], strategy:"auto"|"manual"}
GET    /api/v1/clusters/:id/rebalance/tasks       -- 任务列表
GET    /api/v1/clusters/:id/rebalance/tasks/:tid   -- 任务详情/进度
POST   /api/v1/clusters/:id/rebalance/tasks/:tid/cancel    -- 取消
POST   /api/v1/clusters/:id/rebalance/tasks/:tid/rollback  -- 回滚
```

### 监控/备份/配置/告警（同 V1，略）

---

## 七、CLI 命令设计（完整版）

```bash
# ===== 集群生命周期 =====
chk cluster add --name prod --hosts "ch1:8123,ch2:8123" --user default --password xxx
chk cluster create --name prod --shards 3 --replicas 2 --version 24.8 \
    --nodes "10.0.1.1,10.0.1.2,10.0.1.3" --ssh-user root --ssh-key ~/.ssh/id_rsa
chk cluster list
chk cluster info prod
chk cluster topology prod
chk cluster destroy prod

# ===== 扩容 =====
# 水平扩容 - 加分片
chk scale-out add-shard --cluster prod --node "10.0.2.1" --ssh-user root
# 水平扩容 - 加副本
chk scale-out add-replica --cluster prod --shard 2 --node "10.0.2.2"
# 垂直扩容 - 磁盘
chk scale-up disk --cluster prod --node ch1 --add-disk s3_cold --type s3 \
    --endpoint "https://s3.amazonaws.com/bucket"
# 垂直扩容 - 内存/CPU
chk scale-up memory --cluster prod --node ch1 --max-memory 64GB
chk scale-up cpu --cluster prod --node ch1 --thread-pool 32
# 查看扩容建议
chk scale-suggest --cluster prod

# ===== SQL 巡检 =====
chk inspect run --cluster prod                         # 执行巡检
chk inspect run --cluster prod --mode daily            # 日报模式
chk inspect run --cluster prod --severity critical     # 只看高危
chk inspect findings --cluster prod                    # 查看发现
chk inspect findings --cluster prod --rule R001        # 按规则过滤
chk inspect detail --cluster prod --finding-id 123     # 查看详情+优化建议
chk inspect report --cluster prod --type daily         # 日报
chk inspect rules --cluster prod                       # 查看规则
chk inspect rule add --cluster prod --name "大IN列表" \
    --category big_in_list --threshold 10000 --severity warning

# ===== 资源隔离 =====
chk workload tree --cluster prod                       # 显示 Workload 树
chk workload create --cluster prod --name realtime \
    --resource all_io --weight 60 --priority 0 --max-concurrency 20
chk workload bind-user --cluster prod --workload realtime --user analyst
chk workload stats --cluster prod                      # 各 Workload 实时统计
chk workload apply-template --cluster prod --template olap_isolation

# ===== 数据均衡 =====
chk rebalance detect --cluster prod                    # 检测偏斜
chk rebalance report --cluster prod                    # 偏斜报告
chk rebalance suggest --cluster prod                   # 均衡建议
chk rebalance start --cluster prod --type disk \
    --table mydb.events --from default --to s3_cold    # 磁盘均衡
chk rebalance start --cluster prod --type shard \
    --from-shard 1 --to-shard 4                        # 分片均衡
chk rebalance progress --cluster prod --task-id 123    # 进度
chk rebalance cancel --cluster prod --task-id 123      # 取消

# ===== 监控/查询/备份/配置 =====
chk metrics --cluster prod
chk top --cluster prod
chk query run --cluster prod --sql "SELECT count() FROM system.parts"
chk query kill --cluster prod --query-id xxx
chk query slow --cluster prod --limit 10
chk backup create --cluster prod --tables "db.*"
chk backup restore --cluster prod --name backup_2026_05_15
chk config get --cluster prod --key max_connections
chk alert rule add --cluster prod --metric disk_usage --gt 90 --channel dingtalk
```

---

## 八、项目目录结构

```
chkeeper/
├── cmd/
│   ├── server/                  # Web API 服务入口
│   │   └── main.go
│   ├── cli/                     # CLI 入口
│   │   └── main.go
│   └── version/
│       └── version.go
├── internal/
│   ├── api/                     # HTTP handlers
│   │   ├── cluster.go
│   │   ├── scale.go             # 扩容 API
│   │   ├── inspect.go           # SQL 巡检 API
│   │   ├── workload.go          # 资源隔离 API
│   │   ├── rebalance.go         # 数据均衡 API
│   │   ├── metrics.go
│   │   ├── backup.go
│   │   ├── query.go
│   │   ├── config.go
│   │   └── alert.go
│   ├── service/                 # 业务逻辑层
│   │   ├── cluster_svc.go
│   │   ├── deploy_svc.go        # 集群部署
│   │   ├── scale_svc.go         # 扩容逻辑
│   │   ├── inspect_svc.go       # SQL 巡检引擎
│   │   ├── workload_svc.go      # 资源隔离管理
│   │   ├── rebalance_svc.go     # 数据均衡
│   │   ├── metrics_svc.go
│   │   ├── backup_svc.go
│   │   ├── query_svc.go
│   │   ├── config_svc.go
│   │   └── alert_svc.go
│   ├── inspector/               # SQL 巡检核心
│   │   ├── engine.go            # 巡检引擎
│   │   ├── rules.go             # 内置规则注册
│   │   ├── rule_fullscan.go     # 全表扫描规则
│   │   ├── rule_timerange.go    # 时间跨度规则
│   │   ├── rule_bigresult.go    # 大结果集规则
│   │   ├── rule_highmemory.go   # 高内存规则
│   │   ├── rule_slowquery.go    # 慢查询规则
│   │   ├── rule_noindex.go      # 无索引规则
│   │   ├── rule_cartesian.go    # 笛卡尔积规则
│   │   ├── advisor.go           # 优化建议生成器
│   │   └── llm_advisor.go       # LLM 增强建议（可选）
│   ├── deployer/                # 集群部署器
│   │   ├── deployer.go          # 部署接口
│   │   ├── ssh_executor.go      # SSH 远程执行
│   │   ├── config_generator.go  # 配置文件生成
│   │   └── template/            # 配置模板
│   │       ├── config.xml.tmpl
│   │       ├── users.xml.tmpl
│   │       └── keeper.xml.tmpl
│   ├── repository/              # 数据访问层
│   │   ├── sqlite/
│   │   └── ch/                  # ClickHouse system 表查询
│   ├── model/                   # 数据模型
│   │   ├── cluster.go
│   │   ├── node.go
│   │   ├── finding.go           # 巡检发现
│   │   ├── rebalance.go         # 均衡任务
│   │   ├── workload.go          # 资源隔离
│   │   ├── backup.go
│   │   ├── alert.go
│   │   └── audit.go
│   ├── chclient/                # ClickHouse HTTP 客户端封装
│   │   ├── client.go
│   │   ├── query.go
│   │   ├── metrics.go
│   │   └── workload.go          # Workload Scheduling DDL
│   ├── keeper/                  # ZooKeeper/Keeper 客户端
│   │   └── client.go
│   ├── scheduler/               # 定时任务调度
│   │   └── scheduler.go
│   └── notifier/                # 告警通知
│       ├── dingtalk.go
│       ├── feishu.go
│       └── wechat.go
├── pkg/                         # 可导出的工具包
│   ├── config/
│   ├── logger/
│   └── sqlparser/               # SQL AST 解析工具
│       └── parser.go
├── web/                         # 前端
│   ├── src/
│   │   ├── pages/
│   │   │   ├── Dashboard/           # 总览面板
│   │   │   ├── Clusters/            # 集群管理
│   │   │   ├── ScaleOut/            # 扩容管理
│   │   │   ├── SQLInspect/          # SQL 巡检
│   │   │   ├── Workload/            # 资源隔离
│   │   │   ├── Rebalance/           # 数据均衡
│   │   │   ├── Metrics/             # 监控指标
│   │   │   ├── Backups/             # 备份管理
│   │   │   ├── Queries/             # 查询管理
│   │   │   ├── Config/              # 配置管理
│   │   │   └── Alerts/              # 告警管理
│   │   ├── components/
│   │   │   ├── ClusterTopology/     # ReactFlow 拓扑图
│   │   │   ├── WorkloadTree/        # Workload 树
│   │   │   ├── SkewChart/           # 偏斜图表
│   │   │   └── SQLDiff/             # SQL 对比
│   │   ├── services/
│   │   └── utils/
│   ├── package.json
│   └── vite.config.ts
├── configs/
│   ├── config.yaml
│   └── workload-templates.yaml     # Workload 预设模板
├── deploy/
│   ├── docker-compose.yaml
│   └── Dockerfile
├── scripts/
│   ├── build.sh
│   └── release.sh
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

---

## 九、实施计划（分阶段）

### Phase 1: 基础框架（3天）

| Task | 内容 | 产出 |
|------|------|------|
| 1.1 | 初始化 Go 项目 + 框架依赖 | go.mod, cmd/server, cmd/cli |
| 1.2 | ClickHouse HTTP 客户端封装 | chclient 包 |
| 1.3 | SQLite 元数据层 + 数据迁移 | repository/sqlite |
| 1.4 | 集群注册/导入/列表/详情 API | api/cluster.go |
| 1.5 | SSH 远程执行器 | deployer/ssh_executor.go |
| 1.6 | 集群拓扑自动发现（system.clusters） | cluster_svc.go |
| 1.7 | CLI 集群管理命令 | chk cluster add/list/info/topology |
| 1.8 | 前端项目初始化 | Vite + React + AntD Pro |
| 1.9 | Docker Compose 开发环境 | CH + Keeper + CHKeeper |

### Phase 2: 集群生命周期（3天）

| Task | 内容 | 产出 |
|------|------|------|
| 2.1 | 配置模板生成器 | config_generator.go + XML 模板 |
| 2.2 | 集群从零部署流程 | deploy_svc.go |
| 2.3 | 水平扩容 - 添加分片 | scale_svc.go (add shard) |
| 2.4 | 水平扩容 - 添加副本 | scale_svc.go (add replica) |
| 2.5 | 垂直扩容 - 磁盘扩容 | scale_svc.go (disk scale-up) |
| 2.6 | 垂直扩容 - 内存/CPU 扩容 | scale_svc.go (memory/cpu) |
| 2.7 | 扩容建议分析 | 基于 system 指标的自动建议 |
| 2.8 | 扩容前端页面 | Clusters + ScaleOut 页面 |
| 2.9 | CLI 扩容命令 | chk scale-out / scale-up |

### Phase 3: SQL 智能巡检（4天） ★核心

| Task | 内容 | 产出 |
|------|------|------|
| 3.1 | 巡检引擎框架 | inspector/engine.go |
| 3.2 | 规则 R001 全表扫描检测 | rule_fullscan.go |
| 3.3 | 规则 R002 时间跨度过大 | rule_timerange.go |
| 3.4 | 规则 R003 大结果集 | rule_bigresult.go |
| 3.5 | 规则 R004 高内存查询 | rule_highmemory.go |
| 3.6 | 规则 R005-R012 其余规则 | rule_slowquery.go 等 |
| 3.7 | 优化建议生成器 | advisor.go（规则引擎） |
| 3.8 | LLM 增强建议（可选） | llm_advisor.go |
| 3.9 | 巡检 API + 定时调度 | api/inspect.go |
| 3.10 | 巡检前端页面 | SQLInspect 页面（发现列表+建议详情） |
| 3.11 | CLI 巡检命令 | chk inspect run/findings/detail |

### Phase 4: 资源隔离 + 数据均衡（3天）

| Task | 内容 | 产出 |
|------|------|------|
| 4.1 | Workload Scheduling DDL 封装 | chclient/workload.go |
| 4.2 | Workload 树查询与构建 | workload_svc.go |
| 4.3 | Resource/Workload CRUD API | api/workload.go |
| 4.4 | Workload 模板系统 | workload-templates.yaml |
| 4.5 | 偏斜检测引擎 | rebalance_svc.go (detect) |
| 4.6 | 均衡任务管理 | rebalance_svc.go (execute/track) |
| 4.7 | 磁盘间 Part 迁移 | ALTER MOVE PARTITION 封装 |
| 4.8 | Workload 树前端（ReactFlow） | Workload 页面 |
| 4.9 | 均衡前端页面 | Rebalance 页面 |
| 4.10 | CLI 命令 | chk workload / chk rebalance |

### Phase 5: 监控告警 + 备份（2天）

| Task | 内容 | 产出 |
|------|------|------|
| 5.1 | 指标采集服务 | metrics_svc.go |
| 5.2 | 告警引擎 + 通知渠道 | alert_svc.go + notifier |
| 5.3 | 备份集成 clickhouse-backup | backup_svc.go |
| 5.4 | 监控 Dashboard 前端 | Metrics 页面 |
| 5.5 | 备份管理前端 | Backups 页面 |

### Phase 6: 查询 + 配置 + 完善（2天）

| Task | 内容 | 产出 |
|------|------|------|
| 6.1 | 查询管理（慢查询/Kill/编辑器） | query_svc.go + Monaco |
| 6.2 | 配置管理（热更新/用户/Settings） | config_svc.go |
| 6.3 | 操作审计日志 | audit_log |
| 6.4 | 国际化 i18n | 中英文 |
| 6.5 | go:embed 前端 + 发布 | 单二进制 |
| 6.6 | 文档 | README, 部署指南 |

### 总工时：17天（1人全职）

- **Phase 1-3 (10天)** → MVP 可用（集群管理 + 扩容 + SQL 巡检）
- **Phase 4-6 (7天)** → 完整版（资源隔离 + 数据均衡 + 监控 + 备份）

---

## 十、关键设计决策

### 1. SQL 巡检为什么不用 EXPLAIN？

- `EXPLAIN` 需要实际执行查询，对线上有风险
- 我们基于 `system.query_log` 的**历史执行统计**做分析
- `read_rows / total_rows` 已经能准确判断全表扫描
- `ProfileEvents` 提供详细的 IO/CPU 画像
- 可选：对用户确认的 SQL，再用 `EXPLAIN PLAN` 做深度分析

### 2. 集群部署为什么不走 Kubernetes Operator？

- MVP 阶段优先覆盖物理机/VM 场景（国内主流）
- SSH 部署更通用，不依赖 K8s
- P2 阶段再提供 K8s Operator 模式

### 3. 数据均衡的跨分片迁移怎么实现？

ClickHouse 原生不支持 ALTER TABLE ... MOVE TO SHARD。实现方案：

```
跨分片迁移流程：
1. 源分片: SELECT * FROM table WHERE partition_key = 'X' INTO OUTFILE 'data.tsv'
   或: INSERT INTO FUNCTION remote('target_host', 'db', 'table') SELECT * FROM table WHERE ...
2. 目标分片: INSERT INTO table FORMAT TSV < data.tsv
3. 源分片: ALTER TABLE table DROP PARTITION 'X'
4. 验证: 对比源和目标的 part checksum

更优方案（利用 cluster 表函数）：
INSERT INTO clusterAllReplicas('cluster_name', db, table) 
SELECT * FROM remote('source_host', db, table) 
WHERE _partition = 'X'
```

### 4. 为什么用 SQLite 而不是 MySQL/PostgreSQL？

- 单二进制部署，零外部依赖
- 元数据量小（集群配置/巡检记录），SQLite 足够
- 后续可提供 MySQL/PG 作为可选后端

### 5. SSH 凭据安全

- 所有 SSH 密码/Key 使用 AES-256-GCM 加密存储
- 加密密钥从环境变量或配置文件读取
- 支持跳板机（ProxyJump）场景

---

## 十一、前端页面设计

### 核心页面清单

| 页面 | 核心组件 | 关键交互 |
|------|---------|---------|
| Dashboard | 统计卡片 + 趋势图 + 告警摘要 | 集群健康一览 |
| 集群管理 | 集群列表 + 创建向导 | 注册/创建集群 |
| 集群拓扑 | ReactFlow 拓扑图 | 查看分片/副本分布 |
| 扩容管理 | 向导式扩容流程 | 水平/垂直扩容 |
| SQL 巡检 | 发现列表 + 详情侧栏 | 查看高危SQL+优化建议 |
| 巡检详情 | SQL高亮+问题标注+优化对比 | Before/After SQL 对比 |
| 资源隔离 | Workload树(ReactFlow)+配置表单 | 拖拽调整权重 |
| 数据均衡 | 偏斜热力图+任务列表 | 一键均衡 |
| 监控面板 | ECharts 仪表盘 | 实时指标 |
| 查询管理 | SQL编辑器(Monaco)+结果表 | 执行+Kill |
| 备份管理 | 备份列表+策略配置 | 创建/恢复 |

### SQL 巡检页面交互设计

```
┌──────────────────────────────────────────────────────────────┐
│ SQL 智能巡检                                    [执行巡检]    │
├──────────────────────────────────────────────────────────────┤
│ 过滤: [全部严重度 ▾] [全部规则 ▾] [全部状态 ▾]  搜索: ____  │
├──────────────────────────────────────────────────────────────┤
│ 🔴 Critical  R001 全表扫描  user:admin  db:analytics        │
│    扫描 98.5% 数据 (1.2亿/1.22亿行)  耗时 45s              │
│    [查看详情] [已知晓] [忽略]                                 │
├──────────────────────────────────────────────────────────────┤
│ 🔴 Critical  R002 时间跨度过大  user:etl  db:logs           │
│    查询涉及 365 天数据，建议限制到 7 天                      │
│    [查看详情] [已知晓] [忽略]                                 │
├──────────────────────────────────────────────────────────────┤
│ 🟡 Warning   R003 大结果集  user:analyst  db:events         │
│    返回 580 万行结果                                          │
│    [查看详情] [已知晓] [忽略]                                 │
└──────────────────────────────────────────────────────────────┘

点击 [查看详情] 展开侧栏：
┌────────────────────────────────────────────┐
│ 🔴 R001 全表扫描                            │
│                                            │
│ 原始 SQL:                                  │
│ ┌──────────────────────────────────────┐   │
│ │ SELECT * FROM analytics.events       │   │
│ │ WHERE event_date >= '2025-01-01'     │   │
│ │   AND status = 'active'             │   │
│ └──────────────────────────────────────┘   │
│                                            │
│ 问题分析:                                  │
│ • 扫描率 98.5%，几乎全表扫描              │
│ • 读取 1.2 亿行，仅返回 8.5 万行          │
│ • 耗时 45s，消耗内存 2.3GB                │
│                                            │
│ 💡 优化建议:                               │
│                                            │
│ 1. 利用分区裁剪（影响最大）:              │
│ ┌──────────────────────────────────────┐   │
│ │ SELECT * FROM analytics.events       │   │
│ │ WHERE event_date >= today() - 7     │   │ ← 近7天
│ │   AND status = 'active'             │   │
│ └──────────────────────────────────────┘   │
│ 预计扫描量降低 95%                        │
│                                            │
│ 2. 使用 PREWHERE 优化:                    │
│ ┌──────────────────────────────────────┐   │
│ │ SELECT * FROM analytics.events       │   │
│ │ PREWHERE status = 'active'          │   │ ← 过滤性强的条件前移
│ │ WHERE event_date >= today() - 7     │   │
│ └──────────────────────────────────────┘   │
│                                            │
│ 3. 指定列替代 SELECT *:                   │
│ 可减少 80% 传输量                          │
│                                            │
│ [应用建议1] [应用建议2] [AI深度分析]       │
└────────────────────────────────────────────┘
```

---

## 十二、风险和开放问题

1. **ClickHouse 版本兼容** — Workload Scheduling 需要 v23.11+，资源隔离功能需做版本检测和降级提示
2. **SQL AST 解析** — ClickHouse SQL 方言与 MySQL/PG 有差异，需要支持 ClickHouse 特有语法（ANY JOIN, USING, ARRAY JOIN 等）
3. **跨分片迁移** — 非原子操作，需要完整的回滚机制和一致性校验
4. **SSH 安全** — 远程执行命令风险大，需要白名单命令 + 审批流程
5. **巡检误报** — 某些 ETL 场景全表扫描是合理的，需要支持白名单和规则调优
6. **LLM 建议** — 接入 LLM 增加延迟和成本，需做缓存和降级
7. **大规模集群** — 100+ 节点的并发 SSH 操作需要连接池和超时管理

---

**预计总工时: 17 天（1人全职）**
- MVP（集群管理 + 扩容 + SQL 巡检）：10 天
- 完整版（+资源隔离 + 数据均衡 + 监控 + 备份）：17 天
