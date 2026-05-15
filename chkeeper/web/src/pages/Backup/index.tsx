import React, { useState, useEffect } from 'react';
import {
  Card, Table, Tag, Button, Space, Modal, Form, Input, Select, message, Popconfirm, Spin, Alert,
} from 'antd';
import {
  PlusOutlined, ReloadOutlined, UndoOutlined, DeleteOutlined,
} from '@ant-design/icons';
import { backupAPI, getCachedClusterId } from '../../services/api';

const formatDuration = (seconds: number | null) => {
  if (!seconds) return '-';
  if (seconds < 60) return `${seconds} 秒`;
  return `${(seconds / 60).toFixed(1)} 分钟`;
};

const formatSize = (bytes: number | null) => {
  if (!bytes) return '-';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1048576) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1073741824) return `${(bytes / 1048576).toFixed(1)} MB`;
  return `${(bytes / 1073741824).toFixed(2)} GB`;
};

const Backup: React.FC = () => {
  const [backups, setBackups] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [createModalOpen, setCreateModalOpen] = useState(false);
  const [restoreModalOpen, setRestoreModalOpen] = useState(false);
  const [selectedBackup, setSelectedBackup] = useState<any>(null);
  const [form] = Form.useForm();
  const [restoreForm] = Form.useForm();

  const loadBackups = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await backupAPI.list(getCachedClusterId());
      setBackups(data || []);
    } catch (e: any) {
      setError(e.message || '加载失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadBackups(); }, []);

  const handleCreateBackup = async () => {
    try {
      const values = await form.validateFields();
      await backupAPI.create({
        cluster_id: getCachedClusterId(),
        ...values,
        tables: values.tables || '',
        file_path: values.file_path || '',
      });
      message.success('备份任务已创建');
      setCreateModalOpen(false);
      form.resetFields();
      loadBackups();
    } catch (e: any) {
      if (e.message) message.error(e.message);
    }
  };

  const handleRestore = async () => {
    if (!selectedBackup) return;
    try {
      await backupAPI.restore(getCachedClusterId(), selectedBackup.id);
      message.success('恢复任务已启动');
      setRestoreModalOpen(false);
      restoreForm.resetFields();
      setSelectedBackup(null);
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const handleDelete = async (id: number) => {
    try {
      await backupAPI.delete(getCachedClusterId(), id);
      message.success('备份已删除');
      loadBackups();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const columns = [
    { title: '备份名称', dataIndex: 'backup_name', key: 'backup_name' },
    { title: '类型', dataIndex: 'type', key: 'type', width: 100, render: (v: string) => {
      const map: Record<string, { color: string; text: string }> = {
        full: { color: 'blue', text: '全量' },
        incremental: { color: 'cyan', text: '增量' },
        manual: { color: 'purple', text: '手动' },
        scheduled: { color: 'geekblue', text: '定时' },
      };
      const info = map[v] || { color: 'default', text: v };
      return <Tag color={info.color}>{info.text}</Tag>;
    }},
    { title: '大小', dataIndex: 'size_bytes', key: 'size_bytes', width: 110, render: (v: number) => formatSize(v) },
    { title: '备份表', dataIndex: 'tables', key: 'tables', width: 120, render: (v: string) => v || '-' },
    {
      title: '状态', dataIndex: 'status', key: 'status', width: 100,
      render: (v: string) => {
        const map: Record<string, { color: string; text: string }> = {
          completed: { color: 'success', text: '已完成' },
          running: { color: 'processing', text: '运行中' },
          failed: { color: 'error', text: '失败' },
          pending: { color: 'warning', text: '等待中' },
        };
        const info = map[v] || { color: 'default', text: v };
        return <Tag color={info.color}>{info.text}</Tag>;
      },
    },
    { title: '开始时间', dataIndex: 'started_at', key: 'started_at', width: 180, render: (v: string) => v || '-' },
    {
      title: '操作', key: 'action', width: 180,
      render: (_: any, r: any) => (
        <Space>
          <Button
            type="link"
            icon={<UndoOutlined />}
            disabled={r.status !== 'completed'}
            onClick={() => { setSelectedBackup(r); setRestoreModalOpen(true); }}
          >
            恢复
          </Button>
          <Popconfirm title="确认删除此备份？" onConfirm={() => handleDelete(r.id)} okText="确认" cancelText="取消">
            <Button type="link" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  if (loading) return <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>;

  return (
    <div>
      {error && <Alert type="warning" message="加载失败" description={error} style={{ marginBottom: 16 }} closable afterClose={() => setError(null)} />}

      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateModalOpen(true)}>
            创建备份
          </Button>
        </Space>
        <Button icon={<ReloadOutlined />} onClick={loadBackups}>刷新</Button>
      </div>

      <Table
        rowKey="id"
        columns={columns}
        dataSource={backups}
        size="small"
        locale={{ emptyText: '暂无备份，点击"创建备份"添加' }}
      />

      {/* 创建备份 */}
      <Modal title="创建备份" open={createModalOpen} onOk={handleCreateBackup} onCancel={() => setCreateModalOpen(false)} width={560}>
        <Form form={form} layout="vertical">
          <Form.Item name="tables" label="备份表" extra="格式: database.table，每行一个。留空=全部">
            <Input.TextArea rows={3} placeholder="analytics.events" />
          </Form.Item>
          <Form.Item name="file_path" label="clickhouse-backup 配置路径" extra="留空则不调用 CLI">
            <Input placeholder="/etc/clickhouse-backup/config.yml" />
          </Form.Item>
        </Form>
      </Modal>

      {/* 恢复 */}
      <Modal
        title={`恢复备份: ${selectedBackup?.backup_name || ''}`}
        open={restoreModalOpen}
        onOk={handleRestore}
        onCancel={() => { setRestoreModalOpen(false); setSelectedBackup(null); }}
        width={520}
      >
        <div style={{ marginBottom: 16, padding: 12, background: '#fff7e6', borderRadius: 4 }}>
          <strong>注意：</strong>恢复操作将覆盖目标数据库中已有的数据，请确认操作无误。
        </div>
      </Modal>
    </div>
  );
};

export default Backup;
