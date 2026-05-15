import React from 'react';
import { Card, Col, Row, Statistic, Table, Tag, Spin, Alert } from 'antd';
import {
  ClusterOutlined,
  DesktopOutlined,
  WarningOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import { useClusters, useRunningQueries, useInspectFindings } from '../../services/api';
import { useNavigate } from 'react-router-dom';

const Dashboard: React.FC = () => {
  const navigate = useNavigate();
  const { data: clusters, error: clusterErr } = useClusters();
  const { data: runningQueries } = useRunningQueries('default');
  const { data: findings } = useInspectFindings();

  const clusterList = clusters || [];
  const totalNodes = clusterList.reduce((sum: number, c: any) => sum + (c.node_count || 0), 0);
  const criticalFindings = (findings || []).filter((f: any) => f.severity === 'critical').length;
  const queryCount = runningQueries?.length || 0;

  const findingColumns = [
    { title: '严重级别', dataIndex: 'severity', key: 'severity', width: 100, render: (v: string) => {
      const colorMap: Record<string, string> = { critical: 'red', high: 'orange', medium: 'gold', low: 'blue' };
      return <Tag color={colorMap[v] || 'default'}>{v?.toUpperCase()}</Tag>;
    }},
    { title: '规则名称', dataIndex: 'rule_name', key: 'rule_name' },
    { title: '查询预览', dataIndex: 'query_preview', key: 'query_preview', ellipsis: true },
    { title: '用户', dataIndex: 'user', key: 'user', width: 100 },
    { title: '数据库', dataIndex: 'database', key: 'database', width: 120 },
    { title: '发现时间', dataIndex: 'detected_at', key: 'detected_at', width: 180, render: (v: string) => v || '-' },
  ];

  return (
    <div>
      {clusterErr && <Alert type="error" message="无法连接后端服务" description={String(clusterErr)} style={{ marginBottom: 16 }} />}
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={6}>
          <Card hoverable onClick={() => navigate('/cluster')}>
            <Statistic title="集群数量" value={clusterList.length} prefix={<ClusterOutlined />} />
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="节点总数" value={totalNodes} prefix={<DesktopOutlined />} />
          </Card>
        </Col>
        <Col span={6}>
          <Card hoverable onClick={() => navigate('/inspect')}>
            <Statistic title="严重巡检项" value={criticalFindings} prefix={<WarningOutlined />} valueStyle={{ color: criticalFindings > 0 ? '#cf1322' : undefined }} />
          </Card>
        </Col>
        <Col span={6}>
          <Card hoverable onClick={() => navigate('/query')}>
            <Statistic title="运行中查询" value={queryCount} prefix={<ThunderboltOutlined />} />
          </Card>
        </Col>
      </Row>

      <Row gutter={16}>
        <Col span={14}>
          <Card title="集群状态概览" extra={<a onClick={() => navigate('/cluster')}>查看全部</a>}>
            {clusterList.length === 0 ? (
              <Spin /> 
            ) : (
              clusterList.slice(0, 5).map((c: any) => (
                <Card.Grid key={c.id} style={{ width: '50%', padding: 16 }} hoverable onClick={() => navigate(`/cluster/${c.id}`)}>
                  <div style={{ fontWeight: 600, fontSize: 16 }}>{c.name}</div>
                  <div style={{ color: '#999', marginTop: 4 }}>节点: {c.node_count} | 分片: {c.shard_count || '-'} | 副本: {c.replica_count || '-'}</div>
                  <Tag color={c.status === 'healthy' ? 'green' : 'orange'} style={{ marginTop: 8 }}>
                    {c.status === 'healthy' ? '健康' : c.status || '未知'}
                  </Tag>
                </Card.Grid>
              ))
            )}
          </Card>
        </Col>
        <Col span={10}>
          <Card title="最近巡检发现" extra={<a onClick={() => navigate('/inspect')}>查看全部</a>}>
            <Table
              rowKey="id"
              size="small"
              columns={findingColumns}
              dataSource={(findings || []).slice(0, 5)}
              pagination={false}
            />
          </Card>
        </Col>
      </Row>
    </div>
  );
};

export default Dashboard;
