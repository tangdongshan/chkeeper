import React, { useMemo, useState } from 'react';
import { useParams, useLocation } from 'react-router-dom';
import { Tabs, Card, Descriptions, Table, Tag, Spin, Row, Col, Form, InputNumber, Button, Select, Input, message, Space, Statistic } from 'antd';
import {
  ClusterOutlined, HddOutlined, DashboardOutlined, ApiOutlined,
} from '@ant-design/icons';
import ReactFlow, { Node, Edge, Background, Controls, MarkerType } from 'reactflow';
import 'reactflow/dist/style.css';
import { useCluster, useClusterTopology, clusterAPI, scaleAPI } from '../../services/api';

const OverviewTab: React.FC<{ cluster: any }> = ({ cluster }) => (
  <Row gutter={16}>
    <Col span={8}>
      <Card>
        <Statistic title="节点总数" value={cluster?.node_count || 0} prefix={<HddOutlined />} />
      </Card>
    </Col>
    <Col span={8}>
      <Card>
        <Statistic title="分片数" value={cluster?.shard_count || 0} prefix={<ClusterOutlined />} />
      </Card>
    </Col>
    <Col span={8}>
      <Card>
        <Statistic title="副本数" value={cluster?.replica_count || 0} prefix={<ApiOutlined />} />
      </Card>
    </Col>
  </Row>
);

const TopologyTab: React.FC<{ topology: any }> = ({ topology }) => {
  const { nodes, edges } = useMemo(() => {
    if (!topology || !topology.shards) return { nodes: [], edges: [] };

    const flowNodes: Node[] = [];
    const flowEdges: Edge[] = [];

    const centerX = 400;
    const shardSpacing = 250;

    topology.shards.forEach((shard: any, si: number) => {
      const shardX = centerX - ((topology.shards.length - 1) * shardSpacing) / 2 + si * shardSpacing;
      const shardId = `shard-${shard.shard_num}`;

      flowNodes.push({
        id: shardId,
        position: { x: shardX, y: 50 },
        data: { label: `分片 ${shard.shard_num}` },
        style: { background: '#e6f7ff', border: '2px solid #1890ff', borderRadius: 8, padding: 8, fontWeight: 600 },
      });

      (shard.replicas || []).forEach((replica: any, ri: number) => {
        const replicaId = `replica-${shard.shard_num}-${ri}`;
        const replicaY = 180 + ri * 120;
        flowNodes.push({
          id: replicaId,
          position: { x: shardX - 40 + ri * 80, y: replicaY },
          data: { label: `${replica.host}:${replica.port || 9000}` },
          style: {
            background: replica.is_leader ? '#f6ffed' : '#fff7e6',
            border: `1px solid ${replica.is_leader ? '#52c41a' : '#faad14'}`,
            borderRadius: 6,
            padding: 6,
            fontSize: 12,
          },
        });

        flowEdges.push({
          id: `edge-${shardId}-${replicaId}`,
          source: shardId,
          target: replicaId,
          markerEnd: { type: MarkerType.ArrowClosed },
        });
      });
    });

    return { nodes: flowNodes, edges: flowEdges };
  }, [topology]);

  if (!topology) return <Spin />;

  return (
    <div style={{ height: 500, border: '1px solid #f0f0f0', borderRadius: 8 }}>
      <ReactFlow nodes={nodes} edges={edges} fitView>
        <Background />
        <Controls />
      </ReactFlow>
    </div>
  );
};

const NodesTab: React.FC<{ cluster: any }> = ({ cluster }) => {
  const columns = [
    { title: '主机', dataIndex: 'host', key: 'host' },
    { title: '端口', dataIndex: 'port', key: 'port', width: 80 },
    { title: '分片号', dataIndex: 'shard_num', key: 'shard_num', width: 80 },
    { title: '副本号', dataIndex: 'replica_num', key: 'replica_num', width: 80 },
    { title: '角色', dataIndex: 'is_leader', key: 'is_leader', width: 80, render: (v: boolean) => v ? <Tag color="green">Leader</Tag> : <Tag>Replica</Tag> },
    { title: '状态', dataIndex: 'status', key: 'status', width: 100, render: (v: string) => {
      const colorMap: Record<string, string> = { online: 'green', offline: 'red', unknown: 'default' };
      return <Tag color={colorMap[v] || 'default'}>{v || '未知'}</Tag>;
    }},
    { title: '版本', dataIndex: 'version', key: 'version', width: 120 },
    { title: 'Uptime', dataIndex: 'uptime', key: 'uptime', width: 120 },
  ];

  return (
    <Table
      rowKey="host"
      columns={columns}
      dataSource={cluster?.nodes || []}
      pagination={false}
      size="small"
    />
  );
};

const ScaleTab: React.FC<{ clusterId: string }> = ({ clusterId }) => {
  const [scaleOutForm] = Form.useForm();
  const [scaleUpForm] = Form.useForm();
  const [loading, setLoading] = useState(false);

  const handleScaleOut = async () => {
    try {
      const values = await scaleOutForm.validateFields();
      setLoading(true);
      await scaleAPI.scaleOut({ cluster_id: clusterId, ...values });
      message.success('扩容请求已提交');
      scaleOutForm.resetFields();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  const handleScaleUp = async () => {
    try {
      const values = await scaleUpForm.validateFields();
      setLoading(true);
      await scaleAPI.scaleUp({ cluster_id: clusterId, ...values });
      message.success('升配请求已提交');
      scaleUpForm.resetFields();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Row gutter={24}>
      <Col span={12}>
        <Card title="横向扩容 (Scale Out)" size="small">
          <Form form={scaleOutForm} layout="vertical">
            <Form.Item name="type" label="扩容类型" rules={[{ required: true }]} initialValue="add_replica">
              <Select options={[
                { label: '添加副本', value: 'add_replica' },
                { label: '添加分片', value: 'add_shard' },
              ]} />
            </Form.Item>
            <Form.Item name="shard_num" label="目标分片号" extra="添加副本时需要指定分片号">
              <InputNumber style={{ width: '100%' }} min={1} />
            </Form.Item>
            <Form.Item name="hosts" label="新节点地址" rules={[{ required: true }]} extra="多个地址用逗号分隔">
              <Input placeholder="192.168.1.100, 192.168.1.101" />
            </Form.Item>
            <Form.Item name="user" label="SSH 用户名" initialValue="root">
              <Input />
            </Form.Item>
            <Form.Item>
              <Button type="primary" onClick={handleScaleOut} loading={loading}>提交扩容</Button>
            </Form.Item>
          </Form>
        </Card>
      </Col>
      <Col span={12}>
        <Card title="纵向升配 (Scale Up)" size="small">
          <Form form={scaleUpForm} layout="vertical">
            <Form.Item name="host" label="目标节点" rules={[{ required: true }]}>
              <Input placeholder="节点地址" />
            </Form.Item>
            <Form.Item name="disk" label="磁盘 (GB)">
              <InputNumber style={{ width: '100%' }} min={10} />
            </Form.Item>
            <Form.Item name="memory" label="内存 (GB)">
              <InputNumber style={{ width: '100%' }} min={1} />
            </Form.Item>
            <Form.Item name="cpu_cores" label="CPU 核数">
              <InputNumber style={{ width: '100%' }} min={1} />
            </Form.Item>
            <Form.Item>
              <Button type="primary" onClick={handleScaleUp} loading={loading}>提交升配</Button>
            </Form.Item>
          </Form>
        </Card>
      </Col>
    </Row>
  );
};

const ClusterDetail: React.FC<{ tab?: string }> = ({ tab }) => {
  const { id } = useParams<{ id: string }>();
  const location = useLocation();
  const { data: cluster, error } = useCluster(id);
  const { data: topology } = useClusterTopology(id);

  const searchParams = new URLSearchParams(location.search);
  const defaultTab = tab || searchParams.get('tab') || 'overview';

  if (error) return <Card><div style={{ color: 'red' }}>加载失败: {String(error)}</div></Card>;
  if (!cluster && !error) return <Spin size="large" style={{ display: 'block', margin: '100px auto' }} />;

  return (
    <div>
      <Card style={{ marginBottom: 16 }}>
        <Descriptions title={cluster?.name || '集群详情'} column={4} size="small">
          <Descriptions.Item label="集群ID">{cluster?.id}</Descriptions.Item>
          <Descriptions.Item label="版本">{cluster?.version || '-'}</Descriptions.Item>
          <Descriptions.Item label="状态">
            <Tag color={cluster?.status === 'healthy' ? 'green' : 'orange'}>{cluster?.status === 'healthy' ? '健康' : cluster?.status || '未知'}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="Uptime">{cluster?.uptime || '-'}</Descriptions.Item>
        </Descriptions>
      </Card>

      <Tabs defaultActiveKey={defaultTab} items={[
        { key: 'overview', label: '概览', children: <OverviewTab cluster={cluster} /> },
        { key: 'topology', label: '拓扑视图', children: <TopologyTab topology={topology} /> },
        { key: 'nodes', label: '节点列表', children: <NodesTab cluster={cluster} /> },
        { key: 'scale', label: '扩容管理', children: id ? <ScaleTab clusterId={id} /> : <Spin /> },
      ]} />
    </div>
  );
};

export default ClusterDetail;
