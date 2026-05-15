import React, { useState, useEffect } from 'react';
import {
  Card, Table, Button, Tag, Space, Modal, Form, Select, Progress, message, Row, Col, Statistic, Spin, Alert,
} from 'antd';
import {
  ScanOutlined, ThunderboltOutlined, StopOutlined, ReloadOutlined,
} from '@ant-design/icons';
import { Bar } from '@ant-design/charts';
import { rebalanceAPI, getCachedClusterId } from '../../services/api';

const Rebalance: React.FC = () => {
  const [scanning, setScanning] = useState(false);
  const [skewData, setSkewData] = useState<any[]>([]);
  const [tasks, setTasks] = useState<any[]>([]);
  const [suggestions, setSuggestions] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [form] = Form.useForm();

  const loadTasks = async () => {
    try {
      const data = await rebalanceAPI.listTasks(getCachedClusterId());
      setTasks(data || []);
    } catch { /* ignore */ }
  };

  const loadSkew = async () => {
    setScanning(true);
    setError(null);
    try {
      const report = await rebalanceAPI.getSkewReport(getCachedClusterId());
      if (report) {
        const shards = report.shards || [];
        const disks = report.disks || [];
        const sug = report.suggestions || [];

        // 构建图表数据
        const chartData: any[] = [];
        shards.forEach((s: any) => {
          chartData.push({
            shard: `分片 ${s.shard_num}`,
            type: '数据量',
            value: s.bytes_on_disk ? +(s.bytes_on_disk / 1024 / 1024 / 1024).toFixed(2) : 0,
          });
          chartData.push({
            shard: `分片 ${s.shard_num}`,
            type: '偏斜率',
            value: +(s.skew_pct || 0).toFixed(1),
          });
        });
        disks.forEach((d: any) => {
          chartData.push({
            shard: d.path || (d.name as string),
            type: '使用率',
            value: +(d.usage_pct || 0).toFixed(1),
          });
        });

        setSkewData(chartData);
        setSuggestions(sug);

        message.success('倾斜检测完成');
      }
    } catch (e: any) {
      setError(e.message || '检测失败');
      message.error('检测失败: ' + (e.message || '未知错误'));
    } finally {
      setScanning(false);
    }
  };

  useEffect(() => {
    setLoading(false);
    loadTasks();
  }, []);

  const handleCreateTask = async () => {
    try {
      const values = await form.validateFields();
      await rebalanceAPI.createTask(getCachedClusterId(), {
        type: values.type,
        source: values.source || '',
        target: values.target || '',
        partitions: (values.shards || []).join(','),
      });
      message.success('均衡任务已创建');
      setCreateModalOpen(false);
      form.resetFields();
      loadTasks();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    }
  };

  const barConfig = {
    data: skewData,
    xField: 'value',
    yField: 'shard',
    seriesField: 'type',
    isGroup: true,
    legend: { position: 'top' as const },
    label: {},
  };

  const taskColumns = [
    { title: '任务 ID', dataIndex: 'id', key: 'id' },
    { title: '类型', dataIndex: 'type', key: 'type', render: (v: string) => {
      const map: Record<string, string> = {
        shard_rebalance: '分片均衡',
        disk_rebalance: '磁盘均衡',
        replica_fix: '副本修复',
        tiered_storage: '分层存储',
      };
      return map[v] || v;
    }},
    { title: '配置', dataIndex: 'config', key: 'config', ellipsis: true, render: (v: string) => v ? v.substring(0, 60) + '...' : '-' },
    {
      title: '状态', dataIndex: 'status', key: 'status',
      render: (v: string) => {
        const map: Record<string, { color: string; text: string }> = {
          running: { color: 'processing', text: '运行中' },
          completed: { color: 'success', text: '已完成' },
          failed: { color: 'error', text: '失败' },
          cancelled: { color: 'default', text: '已取消' },
          planned: { color: 'warning', text: '规划中' },
        };
        const info = map[v] || { color: 'default', text: v };
        return <Tag color={info.color}>{info.text}</Tag>;
      },
    },
    { title: '进度', dataIndex: 'progress_pct', key: 'progress_pct', width: 200, render: (v: number, r: any) => (
      <Progress percent={Math.round(v || 0)} status={r.status === 'failed' ? 'exception' : r.status === 'completed' ? 'success' : 'active'} size="small" />
    )},
    { title: '错误信息', dataIndex: 'error_msg', key: 'error_msg', ellipsis: true, render: (v: string) => v ? <Tag color="red">{v}</Tag> : '-' },
    { title: '创建时间', dataIndex: 'created_at', key: 'created_at', width: 180, render: (v: string) => v || '-' },
  ];

  const suggestionColumns = [
    { title: '严重级别', dataIndex: 'severity', key: 'severity', width: 100, render: (v: string) => <Tag color={v === 'high' ? 'red' : v === 'medium' ? 'orange' : 'blue'}>{v?.toUpperCase()}</Tag> },
    { title: '类型', dataIndex: 'type', key: 'type', width: 120 },
    { title: '目标', dataIndex: 'target', key: 'target', width: 150 },
    { title: '详情', dataIndex: 'detail', key: 'detail' },
  ];

  if (loading) return <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>;

  return (
    <div>
      {error && <Alert type="error" message="检测失败" description={error} style={{ marginBottom: 16 }} closable afterClose={() => setError(null)} />}

      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<ScanOutlined />} onClick={loadSkew} loading={scanning}>
            检测倾斜
          </Button>
          <Button icon={<ThunderboltOutlined />} onClick={() => setCreateModalOpen(true)}>
            创建均衡任务
          </Button>
        </Space>
        <Button icon={<ReloadOutlined />} onClick={loadTasks}>刷新</Button>
      </div>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={6}>
          <Card><Statistic title="检测到的倾斜项" value={suggestions.length} valueStyle={{ color: suggestions.length > 0 ? '#cf1322' : undefined }} /></Card>
        </Col>
        <Col span={6}>
          <Card><Statistic title="运行中任务" value={tasks.filter((t: any) => t.status === 'running').length} /></Card>
        </Col>
        <Col span={6}>
          <Card><Statistic title="完成任务" value={tasks.filter((t: any) => t.status === 'completed').length} valueStyle={{ color: '#52c41a' }} /></Card>
        </Col>
        <Col span={6}>
          <Card><Statistic title="失败任务" value={tasks.filter((t: any) => t.status === 'failed').length} valueStyle={{ color: '#ff4d4f' }} /></Card>
        </Col>
      </Row>

      {skewData.length > 0 && (
        <Card title="数据分布图表" style={{ marginBottom: 16 }}>
          <Bar {...barConfig} height={300} />
        </Card>
      )}

      <Card title="均衡建议" style={{ marginBottom: 16 }}>
        <Table rowKey={(r: any, i: number) => String(i)} columns={suggestionColumns} dataSource={suggestions} pagination={false} size="small" locale={{ emptyText: '暂无建议，点击"检测倾斜"扫描' }} />
      </Card>

      <Card title="均衡任务">
        <Table rowKey="id" columns={taskColumns} dataSource={tasks} pagination={false} size="small" locale={{ emptyText: '暂无任务' }} />
      </Card>

      <Modal title="创建均衡任务" open={createModalOpen} onOk={handleCreateTask} onCancel={() => setCreateModalOpen(false)}>
        <Form form={form} layout="vertical">
          <Form.Item name="type" label="均衡类型" rules={[{ required: true }]} initialValue="shard_rebalance">
            <Select options={[
              { label: '分片均衡', value: 'shard_rebalance' },
              { label: '磁盘均衡', value: 'disk_rebalance' },
            ]} />
          </Form.Item>
          <Form.Item name="shards" label="目标分片">
            <Select mode="multiple" placeholder="选择分片" options={[
              { label: '分片 1', value: '1' },
              { label: '分片 2', value: '2' },
              { label: '分片 3', value: '3' },
              { label: '分片 4', value: '4' },
            ]} />
          </Form.Item>
          <Form.Item name="strategy" label="均衡策略" initialValue="auto">
            <Select options={[
              { label: '自动', value: 'auto' },
              { label: '保守', value: 'conservative' },
              { label: '激进', value: 'aggressive' },
            ]} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default Rebalance;
