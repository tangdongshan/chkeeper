import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, Select, Tag, Space, message, Dropdown, Row, Col,
} from 'antd';
import {
  PlusOutlined, ImportOutlined, ReloadOutlined, MoreOutlined, ApiOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router-dom';
import { useClusters, clusterAPI } from '../../services/api';

const ClusterList: React.FC = () => {
  const navigate = useNavigate();
  const { data: clusters, mutate, error } = useClusters();
  const [modalOpen, setModalOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [form] = Form.useForm();
  const [importForm] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [testing, setTesting] = useState(false);

  const handleTestConnection = async () => {
    try {
      const values = await form.validateFields(['hosts', 'user', 'password']);
      setTesting(true);
      const resp = await fetch('/api/v1/clusters/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(values),
      });
      const json = await resp.json();
      if (json.connected) {
        message.success(`连接成功！版本: ${json.version || '未知'}, 主机: ${json.host}:${json.port}`);
      } else {
        message.error(`连接失败: ${json.error || '未知错误'}`);
      }
    } catch (e: any) {
      message.error('测试失败: ' + (e.message || '网络错误'));
    } finally {
      setTesting(false);
    }
  };

  const handleTestConnectionImport = async () => {
    try {
      const values = await importForm.validateFields(['hosts', 'user', 'password']);
      setTesting(true);
      const resp = await fetch('/api/v1/clusters/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(values),
      });
      const json = await resp.json();
      if (json.connected) {
        message.success(`连接成功！版本: ${json.version || '未知'}, 主机: ${json.host}:${json.port}`);
      } else {
        message.error(`连接失败: ${json.error || '未知错误'}`);
      }
    } catch (e: any) {
      message.error('测试失败: ' + (e.message || '网络错误'));
    } finally {
      setTesting(false);
    }
  };

  const handleCreate = async () => {
    try {
      const values = await form.validateFields();
      setLoading(true);
      await clusterAPI.create({
        ...values,
        hosts: values.hosts,
        keeper_hosts: values.keeper_hosts || '',
      });
      message.success('集群创建成功');
      setModalOpen(false);
      form.resetFields();
      mutate();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  const handleImport = async () => {
    try {
      const values = await importForm.validateFields();
      setLoading(true);
      // 构建带端口的 hosts 字符串
      const httpPort = values.http_port || 8123;
      const hostParts = values.hosts.split(',').map((h: string) => h.trim());
      const hostsWithPort = hostParts.map((h: string) => h.includes(':') ? h : `${h}:${httpPort}`).join(',');
      await clusterAPI.create({
        name: values.name,
        hosts: hostsWithPort,
        user: values.user,
        password: values.password || '',
      });
      message.success('集群导入成功');
      setImportOpen(false);
      importForm.resetFields();
      mutate();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id: string) => {
    Modal.confirm({
      title: '确认删除',
      content: '删除集群配置？此操作不可恢复。',
      okText: '确认删除',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: async () => {
        await clusterAPI.delete(Number(id));
        message.success('删除成功');
        mutate();
      },
    });
  };

  const columns = [
    { title: '集群名称', dataIndex: 'name', key: 'name', render: (v: string, r: any) => <a onClick={() => navigate(`/cluster/${r.id}`)}>{v}</a> },
    { title: '节点数', dataIndex: 'node_count', key: 'node_count', width: 80 },
    { title: '分片/副本', key: 'shard_replica', width: 120, render: (_: any, r: any) => `${r.shard_count || '-'}/ ${r.replica_count || '-'}` },
    { title: '版本', dataIndex: 'version', key: 'version', width: 120 },
    {
      title: '状态', dataIndex: 'status', key: 'status', width: 100,
      render: (v: string) => {
        const map: Record<string, { color: string; text: string }> = {
          healthy: { color: 'green', text: '健康' },
          warning: { color: 'orange', text: '告警' },
          error: { color: 'red', text: '异常' },
        };
        const info = map[v] || { color: 'default', text: v || '未知' };
        return <Tag color={info.color}>{info.text}</Tag>;
      },
    },
    {
      title: '操作', key: 'action', width: 100,
      render: (_: any, r: any) => (
        <Dropdown menu={{
          items: [
            { key: 'detail', label: '查看详情', onClick: () => navigate(`/cluster/${r.id}`) },
            { key: 'topology', label: '拓扑视图', onClick: () => navigate(`/cluster/${r.id}`) },
            { key: 'delete', label: '删除', danger: true, onClick: () => handleDelete(r.id) },
          ],
        }}>
          <Button type="text" icon={<MoreOutlined />} />
        </Dropdown>
      ),
    },
  ];

  const formItemLayout = { labelCol: { span: 6 }, wrapperCol: { span: 16 } };

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setModalOpen(true)}>新建集群</Button>
          <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>导入已有集群</Button>
        </Space>
        <Button icon={<ReloadOutlined />} onClick={() => mutate()}>刷新</Button>
      </div>

      <Table
        rowKey="id"
        columns={columns}
        dataSource={clusters || []}
        loading={!clusters && !error}
        pagination={{ pageSize: 10 }}
      />

      {/* 新建集群 */}
      <Modal title="新建集群" open={modalOpen} onOk={handleCreate} onCancel={() => setModalOpen(false)} confirmLoading={loading} width={520}>
        <Form form={form} {...formItemLayout}>
          <Form.Item name="name" label="集群名称" rules={[{ required: true, message: '请输入集群名称' }]}>
            <Input placeholder="例如: prod-cluster-01" />
          </Form.Item>
          <Form.Item name="hosts" label="节点地址" rules={[{ required: true, message: '请输入节点地址' }]} extra="多个地址用逗号分隔">
            <Input placeholder="192.168.1.1, 192.168.1.2" />
          </Form.Item>
          <Form.Item name="user" label="用户名" rules={[{ required: true }]}>
            <Input placeholder="default" />
          </Form.Item>
          <Form.Item name="password" label="密码">
            <Input.Password placeholder="连接密码" />
          </Form.Item>
          <Form.Item label=" ">
            <Button onClick={handleTestConnection} loading={testing} icon={<ApiOutlined />}>
              测试连接
            </Button>
          </Form.Item>
          <Form.Item name="keeper_hosts" label="Keeper 地址" extra="多个地址用逗号分隔，如无 Keeper 可留空">
            <Input placeholder="192.168.1.10:9181, 192.168.1.11:9181" />
          </Form.Item>
        </Form>
      </Modal>

      {/* 导入已有集群 */}
      <Modal title="导入已有集群" open={importOpen} onOk={handleImport} onCancel={() => setImportOpen(false)} confirmLoading={loading} width={520}>
        <Form form={importForm} {...formItemLayout}>
          <Form.Item name="name" label="集群名称" rules={[{ required: true }]}>
            <Input placeholder="集群名称" />
          </Form.Item>
          <Form.Item name="hosts" label="节点地址" rules={[{ required: true }]} extra="多个地址用逗号分隔">
            <Input placeholder="192.168.1.1, 192.168.1.2" />
          </Form.Item>
          <Form.Item name="user" label="用户名" rules={[{ required: true }]}>
            <Input placeholder="default" />
          </Form.Item>
          <Form.Item name="password" label="密码">
            <Input.Password />
          </Form.Item>
          <Form.Item label=" ">
            <Button onClick={handleTestConnectionImport} loading={testing} icon={<ApiOutlined />}>
              测试连接
            </Button>
          </Form.Item>
          <Form.Item name="port" label="端口" initialValue={9000}>
            <Input type="number" />
          </Form.Item>
          <Form.Item name="http_port" label="HTTP 端口" initialValue={8123}>
            <Input type="number" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default ClusterList;
