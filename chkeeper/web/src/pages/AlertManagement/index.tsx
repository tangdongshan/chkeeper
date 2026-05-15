import React, { useState } from 'react';
import {
  Card, Table, Tag, Button, Space, Modal, Form, Input, Select, InputNumber,
  Switch, message, Row, Col, Descriptions,
} from 'antd';
import {
  PlusOutlined, ReloadOutlined, SendOutlined,
  BellOutlined, WechatOutlined, DingdingOutlined,
} from '@ant-design/icons';
import { alertAPI, getCachedClusterId } from '../../services/api';

const AlertManagement: React.FC = () => {
  const [rules, setRules] = useState<any[]>([]);
  const [events, setEvents] = useState<any[]>([]);
  const [testModalOpen, setTestModalOpen] = useState(false);
  const [ruleModalOpen, setRuleModalOpen] = useState(false);
  const [form] = Form.useForm();
  const [testForm] = Form.useForm();
  const [testing, setTesting] = useState(false);

  const loadRules = async () => {
    try {
      const data = await alertAPI.listRules(getCachedClusterId());
      setRules(data || []);
    } catch { }
  };

  const loadEvents = async () => {
    try {
      const data = await alertAPI.listEvents(getCachedClusterId());
      setEvents(data || []);
    } catch { }
  };

  React.useEffect(() => { loadRules(); loadEvents(); }, []);

  const handleCreateRule = async () => {
    try {
      const values = await form.validateFields();
      await alertAPI.createRule(getCachedClusterId(), values);
      message.success('规则已创建');
      setRuleModalOpen(false);
      form.resetFields();
      loadRules();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    }
  };

  const handleTestNotify = async () => {
    try {
      const values = await testForm.validateFields();
      setTesting(true);
      const resp = await fetch(`/api/v1/clusters/${getCachedClusterId()}/alerts/test`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(values),
      });
      const json = await resp.json();
      if (resp.ok) {
        message.success('测试通知已发送: ' + JSON.stringify(json.data));
      } else {
        message.error(json.error || '发送失败');
      }
    } catch (e: any) {
      message.error(e.message || '发送失败');
    } finally {
      setTesting(false);
    }
  };

  const ruleColumns = [
    { title: '规则名称', dataIndex: 'name', key: 'name' },
    { title: '指标', dataIndex: 'metric', key: 'metric' },
    { title: '条件', dataIndex: 'condition', key: 'condition', width: 80 },
    { title: '阈值', dataIndex: 'threshold', key: 'threshold', width: 100 },
    {
      title: '级别', dataIndex: 'severity', key: 'severity', width: 100,
      render: (v: string) => {
        const map: Record<string, { color: string; text: string }> = {
          critical: { color: 'red', text: '严重' },
          warning: { color: 'orange', text: '警告' },
          info: { color: 'blue', text: '信息' },
        };
        const info = map[v] || { color: 'default', text: v };
        return <Tag color={info.color}>{info.text}</Tag>;
      },
    },
    {
      title: '启用', dataIndex: 'enabled', key: 'enabled', width: 80,
      render: (v: boolean) => <Switch disabled checked={v} />,
    },
  ];

  const eventColumns = [
    { title: '消息', dataIndex: 'message', key: 'message', ellipsis: true },
    {
      title: '级别', dataIndex: 'severity', key: 'severity', width: 80,
      render: (v: string) => <Tag color={v === 'critical' ? 'red' : 'orange'}>{v}</Tag>,
    },
    { title: '触发时间', dataIndex: 'fired_at', key: 'fired_at', width: 180 },
  ];

  const channels = [
    { label: '飞书 Webhook', value: 'feishu', icon: <SendOutlined /> },
    { label: '钉钉 Webhook', value: 'dingtalk', icon: <DingdingOutlined /> },
    { label: '企业微信 Webhook', value: 'wecom', icon: <WechatOutlined /> },
  ];

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setRuleModalOpen(true)}>
            新建规则
          </Button>
          <Button icon={<SendOutlined />} onClick={() => setTestModalOpen(true)}>
            测试通知
          </Button>
        </Space>
        <Button icon={<ReloadOutlined />} onClick={() => { loadRules(); loadEvents(); }}>
          刷新
        </Button>
      </div>

      <Row gutter={16}>
        <Col span={14}>
          <Card title="告警规则" size="small">
            <Table
              rowKey="id"
              columns={ruleColumns}
              dataSource={rules}
              pagination={false}
              size="small"
              locale={{ emptyText: '暂无规则，点击"新建规则"添加' }}
            />
          </Card>
        </Col>
        <Col span={10}>
          <Card title="通知渠道" size="small">
            {channels.map((ch) => (
              <Card.Grid key={ch.value} style={{ width: '100%', padding: 12 }}>
                <Space>
                  {ch.icon}
                  <span>{ch.label}</span>
                </Space>
              </Card.Grid>
            ))}
          </Card>
        </Col>
      </Row>

      <Card title="最近告警事件" size="small" style={{ marginTop: 16 }}>
        <Table
          rowKey="id"
          columns={eventColumns}
          dataSource={events}
          pagination={{ pageSize: 10 }}
          size="small"
        />
      </Card>

      {/* 新建规则 */}
      <Modal title="新建告警规则" open={ruleModalOpen} onOk={handleCreateRule} onCancel={() => setRuleModalOpen(false)} width={560}>
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="规则名称" rules={[{ required: true }]}>
            <Input placeholder="例如: CPU 使用率过高" />
          </Form.Item>
          <Form.Item name="metric" label="监控指标" rules={[{ required: true }]}>
            <Select options={[
              { label: 'CPU 使用率', value: 'cpu_usage' },
              { label: '内存使用率', value: 'memory_usage' },
              { label: '磁盘使用率', value: 'disk_usage' },
              { label: '副本延迟', value: 'replica_delay' },
              { label: '查询错误率', value: 'query_error_rate' },
              { label: 'Merge 积压', value: 'merge_backlog' },
            ]} />
          </Form.Item>
          <Form.Item name="condition" label="触发条件" initialValue="gt">
            <Select options={[
              { label: '大于 (>)', value: 'gt' },
              { label: '小于 (<)', value: 'lt' },
              { label: '大于等于 (>=)', value: 'gte' },
              { label: '小于等于 (<=)', value: 'lte' },
            ]} />
          </Form.Item>
          <Form.Item name="threshold" label="阈值" rules={[{ required: true }]}>
            <InputNumber style={{ width: '100%' }} placeholder="80" />
          </Form.Item>
          <Form.Item name="severity" label="告警级别" initialValue="warning">
            <Select options={[
              { label: '严重 (Critical)', value: 'critical' },
              { label: '警告 (Warning)', value: 'warning' },
              { label: '信息 (Info)', value: 'info' },
            ]} />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked" initialValue={true}>
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      {/* 测试通知 */}
      <Modal title="测试告警通知" open={testModalOpen} onOk={handleTestNotify} onCancel={() => setTestModalOpen(false)} confirmLoading={testing} width={560}>
        <Form form={testForm} layout="vertical">
          <Form.Item name="channel" label="通知渠道" rules={[{ required: true }]}>
            <Select options={channels} placeholder="选择通知渠道" />
          </Form.Item>
          <Form.Item name="webhook" label="Webhook URL" rules={[{ required: true }]} extra="从飞书/钉钉/企微群机器人获取">
            <Input placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..." />
          </Form.Item>
          <Form.Item name="title" label="告警标题" initialValue="CHKeeper 测试告警">
            <Input />
          </Form.Item>
          <Form.Item name="message" label="告警内容" initialValue="集群 prod-cluster-01 CPU 使用率超过 85%，当前值 92.3%。">
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default AlertManagement;
