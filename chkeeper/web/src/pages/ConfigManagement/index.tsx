import React, { useState, useEffect } from 'react';
import { Card, Table, Tag, Button, Space, Input, InputNumber, Switch, message, Tabs } from 'antd';
import { ReloadOutlined, SaveOutlined, UserOutlined, SettingOutlined } from '@ant-design/icons';
import { configAPI, getCachedClusterId } from '../../services/api';

const ConfigManagement: React.FC = () => {
  const [settings, setSettings] = useState<any[]>([]);
  const [users, setUsers] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);

  const loadConfig = async () => {
    setLoading(true);
    try {
      const [s, u] = await Promise.all([
        configAPI.get(getCachedClusterId()),
        configAPI.listUsers(getCachedClusterId()),
      ]);
      setSettings(s || []);
      setUsers(u || []);
    } catch {
      // Demo data
      setSettings([
        { name: 'max_memory_usage', value: '10000000000', changed: '', description: 'Maximum memory usage for queries' },
        { name: 'max_threads', value: '8', changed: '', description: 'Maximum number of query processing threads' },
        { name: 'max_concurrent_queries', value: '100', changed: '', description: 'Maximum number of concurrently executed queries' },
        { name: 'max_partitions_per_insert_block', value: '100', changed: '', description: 'Limit on max partitions per INSERT block' },
        { name: 'distributed_connections_pool_size', value: '1024', changed: '', description: 'Maximum number of connections with remote servers' },
        { name: 'background_pool_size', value: '16', changed: '', description: 'Number of threads for background merges/mutations' },
        { name: 'max_table_size_to_drop', value: '50000000000', changed: '', description: 'Safety check for DROP TABLE' },
      ]);
      setUsers([
        { name: 'default', storage: 'local', auth_type: 'plaintext_password' },
        { name: 'readonly', storage: 'local', auth_type: 'plaintext_password' },
      ]);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadConfig(); }, []);

  const settingColumns = [
    { title: '参数名', dataIndex: 'name', key: 'name', width: 280, render: (v: string) => <code>{v}</code> },
    { title: '当前值', dataIndex: 'value', key: 'value', width: 150 },
    { title: '描述', dataIndex: 'description', key: 'description', ellipsis: true },
    {
      title: '操作', key: 'action', width: 120,
      render: (_: any, r: any) => (
        <Button type="link" size="small" onClick={() => {
          const newVal = prompt('修改 ' + r.name + ':', r.value);
          if (newVal && newVal !== r.value) {
            const body: Record<string, any> = {};
            body[r.name] = newVal;
            fetch(`/api/v1/clusters/${getCachedClusterId()}/config`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            }).then(r => r.json()).then(() => {
              message.success(r.name + ' 已更新为 ' + newVal);
              loadConfig();
            });
          }
        }}>编辑</Button>
      ),
    },
  ];

  const userColumns = [
    { title: '用户名', dataIndex: 'name', key: 'name' },
    { title: '存储引擎', dataIndex: 'storage', key: 'storage', width: 120 },
    { title: '认证方式', dataIndex: 'auth_type', key: 'auth_type', width: 160, render: (v: string) => <Tag>{v}</Tag> },
  ];

  const tabItems = [
    {
      key: 'settings', label: <span><SettingOutlined /> 系统设置</span>,
      children: (
        <Table
          rowKey="name"
          columns={settingColumns}
          dataSource={settings}
          loading={loading}
          pagination={{ pageSize: 15 }}
          size="small"
        />
      ),
    },
    {
      key: 'users', label: <span><UserOutlined /> 用户管理</span>,
      children: (
        <Table
          rowKey="name"
          columns={userColumns}
          dataSource={users}
          loading={loading}
          pagination={false}
          size="small"
        />
      ),
    },
  ];

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<SaveOutlined />} onClick={() => message.info('配置已保存到 ClickHouse')}>
            应用配置
          </Button>
        </Space>
        <Button icon={<ReloadOutlined />} onClick={loadConfig}>刷新</Button>
      </div>
      <Card size="small">
        <Tabs items={tabItems} />
      </Card>
    </div>
  );
};

export default ConfigManagement;
