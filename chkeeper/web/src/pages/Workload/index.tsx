import React, { useState, useEffect, useMemo } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, Select, Tag, Space, Row, Col, message, Spin, Alert,
} from 'antd';
import { PlusOutlined, EditOutlined, AppstoreOutlined, ReloadOutlined, DeleteOutlined } from '@ant-design/icons';
import ReactFlow, { Node, Edge, Background, Controls, MarkerType } from 'reactflow';
import 'reactflow/dist/style.css';
import { workloadAPI, getCachedClusterId } from '../../services/api';

const TEMPLATES = [
  { label: '默认模板 - 通用资源池', value: 'default' },
  { label: 'ETL 模板 - 批处理优先', value: 'etl' },
  { label: '查询模板 - 交互查询优先', value: 'query' },
  { label: '混合模板 - 均衡分配', value: 'mixed' },
];

const Workload: React.FC = () => {
  const [workloads, setWorkloads] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingItem, setEditingItem] = useState<any>(null);
  const [form] = Form.useForm();

  const loadWorkloads = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await workloadAPI.getTree(getCachedClusterId());
      setWorkloads(data || []);
    } catch (e: any) {
      setError(e.message || '加载失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadWorkloads(); }, []);

  const { flowNodes, flowEdges } = useMemo(() => {
    const nodes: Node[] = [];
    const edges: Edge[] = [];

    if (!workloads || workloads.length === 0) return { flowNodes: [], flowEdges: [] };

    // 解析配置中的 weight, priority, max_concurrency
    const parseConfig = (item: any) => {
      try {
        const cfg = JSON.parse(item.config || '{}');
        return {
          weight: cfg.weight || 50,
          priority: cfg.priority || 0,
          maxConcurrency: cfg.max_concurrency || 50,
        };
      } catch {
        return { weight: 50, priority: 0, maxConcurrency: 50 };
      }
    };

    // 构建目录树
    const childrenOf = (parentId: string | null) =>
      workloads.filter((w: any) => (w.parent_workload || null) === parentId);

    const layout = (items: any[], parentId: string | null, x: number, y: number, width: number) => {
      const children = items.filter((i: any) => (i.parent_workload || null) === parentId);
      if (children.length === 0) return;

      const childWidth = width / children.length;
      children.forEach((child: any, idx: number) => {
        const nodeX = x + idx * childWidth;
        const nodeId = String(child.id);
        const cfg = parseConfig(child);

        nodes.push({
          id: nodeId,
          position: { x: nodeX + childWidth / 2 - 80, y },
          data: { label: `${child.workload_name || child.resource_name}\n权重: ${cfg.weight} | 并发: ${cfg.maxConcurrency}` },
          style: {
            background: !parentId ? '#e6f7ff' : '#f6ffed',
            border: `2px solid ${!parentId ? '#1890ff' : '#52c41a'}`,
            borderRadius: 8,
            padding: 12,
            fontSize: 12,
            whiteSpace: 'pre-line',
            textAlign: 'center',
            width: 160,
          },
        });

        if (parentId) {
          edges.push({
            id: `edge-${parentId}-${nodeId}`,
            source: parentId,
            target: nodeId,
            markerEnd: { type: MarkerType.ArrowClosed },
            style: { stroke: '#bfbfbf' },
          });
        }

        layout(items, String(child.id), nodeX, y + 120, childWidth);
      });
    };

    layout(workloads, null, 0, 50, 900);
    return { flowNodes: nodes, flowEdges: edges };
  }, [workloads]);

  const handleSave = async () => {
    try {
      const values = await form.validateFields();
      const payload = {
        ...values,
        resource_name: values.resource_name || `${values.workload_name || 'pool'}_resource`,
        bound_users: values.bound_users || '',
      };

      if (editingItem) {
        await workloadAPI.update(getCachedClusterId(), editingItem.id, values);
        message.success('已更新');
      } else {
        await workloadAPI.create(getCachedClusterId(), payload);
        message.success('已创建');
      }

      setModalOpen(false);
      form.resetFields();
      setEditingItem(null);
      loadWorkloads();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    }
  };

  const handleEdit = (item: any) => {
    setEditingItem(item);
    form.setFieldsValue({
      workload_name: item.workload_name,
      resource_name: item.resource_name,
      parent_workload: item.parent_workload,
      weight: item.config ? (() => { try { return JSON.parse(item.config).weight || 50; } catch { return 50; } })() : 50,
      priority: item.config ? (() => { try { return JSON.parse(item.config).priority || 0; } catch { return 0; } })() : 0,
      max_concurrency: item.config ? (() => { try { return JSON.parse(item.config).max_concurrency || 50; } catch { return 50; } })() : 50,
      bound_users: item.bound_users || '',
    });
    setModalOpen(true);
  };

  const columns = [
    { title: '名称', dataIndex: 'workload_name', key: 'workload_name' },
    { title: '资源名', dataIndex: 'resource_name', key: 'resource_name', render: (v: string) => v || '-' },
    { title: '父级', dataIndex: 'parent_workload', key: 'parent_workload', render: (v: string) => workloads.find((w: any) => String(w.id) === v)?.workload_name || '-' },
    { title: '绑定的用户', dataIndex: 'bound_users', key: 'bound_users', render: (v: string) => v ? v.split(',').map((u: string) => <Tag key={u}>{u.trim()}</Tag>) : '-' },
    { title: '创建时间', dataIndex: 'created_at', key: 'created_at', width: 180, render: (v: string) => v || '-' },
    {
      title: '操作', key: 'action', width: 80,
      render: (_: any, r: any) => (
        <Button type="link" icon={<EditOutlined />} onClick={() => handleEdit(r)}>编辑</Button>
      ),
    },
  ];

  const formItemLayout = { labelCol: { span: 6 }, wrapperCol: { span: 16 } };

  if (loading) return <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>;

  return (
    <div>
      {error && <Alert type="warning" message="加载失败" description={error + ' — 使用本地模式'} style={{ marginBottom: 16 }} closable afterClose={() => setError(null)} />}

      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditingItem(null); form.resetFields(); setModalOpen(true); }}>
            新建资源池
          </Button>
          <Select placeholder="应用模板" style={{ width: 240 }} onChange={(v) => message.info(`已选择模板: ${TEMPLATES.find((t) => t.value === v)?.label}`)} options={TEMPLATES} />
        </Space>
        <Button icon={<ReloadOutlined />} onClick={loadWorkloads}>刷新</Button>
      </div>

      <Card title="工作负载树" style={{ marginBottom: 16 }}>
        {workloads.length === 0 ? (
          <div style={{ height: 300, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#999' }}>
            暂无资源池，点击"新建资源池"创建
          </div>
        ) : (
          <div style={{ height: 400, border: '1px solid #f0f0f0', borderRadius: 8 }}>
            <ReactFlow nodes={flowNodes} edges={flowEdges} fitView>
              <Background />
              <Controls />
            </ReactFlow>
          </div>
        )}
      </Card>

      <Card title="资源列表">
        <Table rowKey="id" columns={columns} dataSource={workloads} pagination={false} size="small" locale={{ emptyText: '暂无数据' }} />
      </Card>

      <Modal
        title={editingItem ? '编辑资源池' : '新建资源池'}
        open={modalOpen}
        onOk={handleSave}
        onCancel={() => { setModalOpen(false); setEditingItem(null); }}
        width={560}
      >
        <Form form={form} {...formItemLayout}>
          <Form.Item name="workload_name" label="名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input placeholder="资源池名称" />
          </Form.Item>
          <Form.Item name="resource_name" label="资源名称" extra="对应 ClickHouse CREATE RESOURCE 名称">
            <Input placeholder="不填则自动生成" />
          </Form.Item>
          <Form.Item name="parent_workload" label="父资源池">
            <Select
              placeholder="选择父资源池"
              allowClear
              options={workloads.map((w: any) => ({ label: w.workload_name || w.resource_name, value: String(w.id) }))}
            />
          </Form.Item>
          <Form.Item name="weight" label="权重" rules={[{ required: true }]} initialValue={50}>
            <Input type="number" min={0} max={100} suffix="%" />
          </Form.Item>
          <Form.Item name="priority" label="优先级" initialValue={0}>
            <Input type="number" min={0} max={10} />
          </Form.Item>
          <Form.Item name="max_concurrency" label="最大并发" initialValue={50}>
            <Input type="number" min={1} />
          </Form.Item>
          <Form.Item name="bound_users" label="绑定的用户" extra="多个用户用逗号分隔">
            <Input placeholder="user1, user2" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default Workload;
