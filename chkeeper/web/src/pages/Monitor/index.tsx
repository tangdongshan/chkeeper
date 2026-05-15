import React, { useEffect, useState } from 'react';
import { Card, Row, Col, Select, Tag, Table, Spin, Space, Alert } from 'antd';
import { Line } from '@ant-design/charts';
import { metricsAPI, getCachedClusterId } from '../../services/api';

const formatBytes = (bytes: number) => {
  if (!bytes) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1048576) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1073741824) return `${(bytes / 1048576).toFixed(1)} MB`;
  return `${(bytes / 1073741824).toFixed(2)} GB`;
};

const Monitor: React.FC = () => {
  const [metrics, setMetrics] = useState<any>({});
  const [disks, setDisks] = useState<any[]>([]);
  const [replicas, setReplicas] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedNode, setSelectedNode] = useState<string | undefined>(undefined);

  const loadData = async () => {
    setLoading(true);
    setError(null);
    try {
      const cid = getCachedClusterId();
      const [m, d, r] = await Promise.all([
        metricsAPI.get(cid).catch(() => ({})),
        metricsAPI.getDisks(cid).catch(() => []),
        metricsAPI.getReplicas(cid).catch(() => []),
      ]);
      setMetrics(m);
      setDisks(d || []);
      setReplicas(r || []);
    } catch (e: any) {
      setError(e.message || '加载失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadData(); }, []);

  // 构建图表数据
  const metricMap = metrics?.metrics || {};
  const metricKeys = Object.keys(metricMap).slice(0, 10);
  const timeSeriesData = metricKeys.map((key) => ({
    metric: key,
    value: metricMap[key],
    time: new Date().toLocaleTimeString('zh-CN'),
  }));

  // 磁盘图表
  const diskChartData = (disks || []).map((d: any) => ({
    name: d.name || d.path || 'unknown',
    usage: d.free_space && d.total_space
      ? ((d.total_space - d.free_space) / d.total_space * 100).toFixed(1)
      : d.usage_pct || 0,
    free: d.free || formatBytes(d.free_space),
    total: d.total || formatBytes(d.total_space),
  }));

  // 副本状态数据
  const replicaList = (replicas || []).map((r: any) => ({
    host: r.replica_name || `${r.database}.${r.table}`,
    shard: r.shard_num || '-',
    replica: r.replica_num || '-',
    database: r.database,
    table: r.table,
    is_leader: r.is_leader === 1 || r.is_leader === true,
    lag: r.absolute_delay || r.relative_delay || 0,
    zk_path: r.zookeeper_path || '',
    status: (r.is_readonly === 1 || r.is_readonly === true)
      ? 'error'
      : (r.absolute_delay || 0) > 60
        ? 'warning'
        : 'healthy',
  }));

  const cpuConfig = {
    data: timeSeriesData,
    xField: 'metric',
    yField: 'value',
    yAxis: { title: { text: '值' } },
    smooth: true,
    colorField: 'metric',
  };

  const diskConfig = {
    data: diskChartData,
    xField: 'name',
    yField: 'usage',
    colorField: 'name',
    yAxis: { max: 100, title: { text: '使用率 %' } },
    label: {},
  };

  const replicaColumns = [
    { title: '名称', dataIndex: 'host', key: 'host', ellipsis: true },
    { title: '数据库', dataIndex: 'database', key: 'database', width: 100 },
    { title: '表', dataIndex: 'table', key: 'table', width: 120, ellipsis: true },
    { title: '角色', dataIndex: 'is_leader', key: 'is_leader', width: 80, render: (v: boolean) => v ? <Tag color="blue">Leader</Tag> : <Tag>Replica</Tag> },
    { title: '复制延迟 (秒)', dataIndex: 'lag', key: 'lag', width: 130, render: (v: number) => v === 0 ? <Tag color="green">0</Tag> : v < 10 ? <Tag color="orange">{v}s</Tag> : <Tag color="red">{v}s</Tag> },
    { title: '状态', dataIndex: 'status', key: 'status', width: 100, render: (v: string) => {
      const map: Record<string, { color: string; text: string }> = {
        healthy: { color: 'green', text: '健康' },
        warning: { color: 'orange', text: '告警' },
        error: { color: 'red', text: '异常' },
      };
      const info = map[v] || { color: 'default', text: v };
      return <Tag color={info.color}>{info.text}</Tag>;
    }},
  ];

  if (loading) return <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>;

  return (
    <div>
      {error && <Alert type="error" message="加载监控数据失败" description={error} style={{ marginBottom: 16 }} closable />}

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={12}>
          <Card title="实时指标" size="small" extra={<a onClick={loadData}>刷新</a>}>
            {metricKeys.length === 0 ? (
              <div style={{ color: '#999', textAlign: 'center', padding: 24 }}>暂无指标数据</div>
            ) : (
              <Line {...cpuConfig} height={250} />
            )}
          </Card>
        </Col>
        <Col span={12}>
          <Card title="磁盘使用率" size="small">
            {diskChartData.length === 0 ? (
              <div style={{ color: '#999', textAlign: 'center', padding: 24 }}>暂无磁盘数据</div>
            ) : (
              <Line {...diskConfig} height={250} />
            )}
          </Card>
        </Col>
      </Row>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={24}>
          <Card title="指标详情" size="small" extra={<a onClick={loadData}>刷新</a>}>
            <Row gutter={[16, 8]}>
              {metricKeys.slice(0, 20).map((key) => (
                <Col key={key} span={6}>
                  <Card.Grid style={{ width: '100%', padding: '8px 12px' }}>
                    <div style={{ fontSize: 12, color: '#999' }}>{key}</div>
                    <div style={{ fontSize: 16, fontWeight: 600 }}>{metricMap[key]}</div>
                  </Card.Grid>
                </Col>
              ))}
              {metricKeys.length === 0 && <div style={{ padding: 16, color: '#999' }}>暂无指标</div>}
            </Row>
          </Card>
        </Col>
      </Row>

      <Card title="副本健康状态" size="small" extra={<a onClick={loadData}>刷新</a>}>
        <Table
          rowKey={(r: any) => r.host + r.database + r.table}
          columns={replicaColumns}
          dataSource={replicaList}
          pagination={{ pageSize: 15 }}
          size="small"
          locale={{ emptyText: '暂无副本数据' }}
        />
      </Card>
    </div>
  );
};

export default Monitor;
