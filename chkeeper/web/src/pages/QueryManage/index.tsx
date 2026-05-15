import React, { useState, useEffect } from 'react';
import {
  Card, Table, Tag, Button, Space, Tabs, Modal, message, Input, Select, Spin, Alert,
} from 'antd';
import {
  StopOutlined, ReloadOutlined, PlayCircleOutlined,
} from '@ant-design/icons';
import Editor from '@monaco-editor/react';
import { queryAPI, getCachedClusterId } from '../../services/api';

const formatBytes = (bytes: number) => {
  if (!bytes) return '-';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1048576) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1073741824) return `${(bytes / 1048576).toFixed(1)} MB`;
  return `${(bytes / 1073741824).toFixed(2)} GB`;
};

const formatRows = (rows: number) => {
  if (!rows) return '-';
  if (rows < 1000) return `${rows}`;
  if (rows < 1000000) return `${(rows / 1000).toFixed(1)}K`;
  if (rows < 1000000000) return `${(rows / 1000000).toFixed(1)}M`;
  return `${(rows / 1000000000).toFixed(2)}B`;
};

const QueryManage: React.FC = () => {
  const [runningQueries, setRunningQueries] = useState<any[]>([]);
  const [slowQueries, setSlowQueries] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [sql, setSql] = useState('-- 输入 SQL 查询\nSELECT \n  toStartOfHour(event_time) AS hour,\n  count() AS cnt\nFROM system.query_log\nGROUP BY hour\nORDER BY hour DESC\nLIMIT 24;');
  const [queryResult, setQueryResult] = useState<any>(null);
  const [executing, setExecuting] = useState(false);
  const [resultColumns, setResultColumns] = useState<any[]>([]);

  const loadData = async () => {
    setLoading(true);
    setError(null);
    try {
      const cid = getCachedClusterId();
      const [running, slow] = await Promise.all([
        queryAPI.getRunning(cid).catch(() => []),
        queryAPI.getSlow(cid).catch(() => []),
      ]);
      setRunningQueries(running || []);
      setSlowQueries(slow || []);
    } catch (e: any) {
      setError(e.message || '加载失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadData(); }, []);

  const handleKill = (queryId: string) => {
    Modal.confirm({
      title: '确认 Kill',
      content: `确定要终止查询 ${queryId}？`,
      okText: '确认终止',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await queryAPI.kill(getCachedClusterId(), queryId);
          message.success(`查询 ${queryId} 已终止`);
          loadData();
        } catch (e: any) {
          message.error(e.message || '终止失败');
        }
      },
    });
  };

  const handleExecute = async () => {
    if (!sql.trim()) {
      message.warning('请输入 SQL 语句');
      return;
    }
    try {
      setExecuting(true);
      const result = await queryAPI.execute(getCachedClusterId(), sql);
      setQueryResult(result);
      if (result?.columns) {
        setResultColumns(result.columns.map((c: any) => ({
          title: c.name,
          dataIndex: c.name,
          key: c.name,
          ellipsis: true,
        })));
      } else if (result?.rows?.length > 0) {
        setResultColumns(Object.keys(result.rows[0]).map((k) => ({
          title: k,
          dataIndex: k,
          key: k,
          ellipsis: true,
        })));
      }
      message.success('查询执行成功');
    } catch (e: any) {
      message.error(e.message || '执行失败');
      setQueryResult({ error: e.message });
    } finally {
      setExecuting(false);
    }
  };

  const runningColumns = [
    { title: '查询 ID', dataIndex: 'query_id', key: 'query_id', width: 120 },
    { title: '查询语句', dataIndex: 'query', key: 'query', ellipsis: true },
    { title: '用户', dataIndex: 'user', key: 'user', width: 80 },
    { title: '耗时 (秒)', dataIndex: 'elapsed', key: 'elapsed', width: 100, render: (v: number) => {
      if (!v) return '-';
      return <Tag color={v > 300 ? 'red' : v > 60 ? 'orange' : 'blue'}>{v.toFixed(1)}s</Tag>;
    }},
    { title: '内存', dataIndex: 'memory_usage', key: 'memory_usage', width: 100, render: (v: number) => formatBytes(v) },
    { title: '扫描行数', dataIndex: 'read_rows', key: 'read_rows', width: 100, render: (v: number) => formatRows(v) },
    {
      title: '操作', key: 'action', width: 80,
      render: (_: any, r: any) => (
        <Button type="link" danger icon={<StopOutlined />} onClick={() => handleKill(r.query_id)}>Kill</Button>
      ),
    },
  ];

  const slowColumns = [
    { title: '查询 ID', dataIndex: 'query_id', key: 'query_id', width: 120 },
    { title: '查询语句', dataIndex: 'query', key: 'query', ellipsis: true },
    { title: '用户', dataIndex: 'user', key: 'user', width: 80 },
    { title: '耗时 (秒)', dataIndex: 'query_duration_ms', key: 'query_duration_ms', width: 110, render: (v: number) => {
      const secs = v / 1000;
      return <Tag color={secs > 60 ? 'red' : secs > 30 ? 'orange' : 'blue'}>{secs.toFixed(1)}s</Tag>;
    }},
    { title: '扫描行数', dataIndex: 'read_rows', key: 'read_rows', width: 100, render: (v: number) => formatRows(v) },
    { title: '内存', dataIndex: 'memory_usage', key: 'memory_usage', width: 100, render: (v: number) => formatBytes(v) },
    { title: '数据库', dataIndex: 'database', key: 'database', width: 120, render: (v: string) => v || '-' },
  ];

  if (loading) return <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>;

  return (
    <div>
      {error && <Alert type="warning" message="加载失败" description={error} style={{ marginBottom: 16 }} closable afterClose={() => setError(null)} />}

      <Tabs defaultActiveKey="running" items={[
        {
          key: 'running',
          label: `运行中查询 (${runningQueries.length})`,
          children: (
            <>
              <div style={{ marginBottom: 12 }}>
                <Button icon={<ReloadOutlined />} onClick={loadData}>刷新</Button>
              </div>
              <Table
                rowKey="query_id"
                columns={runningColumns}
                dataSource={runningQueries}
                pagination={false}
                size="small"
                locale={{ emptyText: '没有运行中的查询' }}
              />
            </>
          ),
        },
        {
          key: 'slow',
          label: `慢查询 (${slowQueries.length})`,
          children: (
            <>
              <div style={{ marginBottom: 12 }}>
                <Space>
                  <Button icon={<ReloadOutlined />} onClick={loadData}>刷新</Button>
                </Space>
              </div>
              <Table
                rowKey="query_id"
                columns={slowColumns}
                dataSource={slowQueries}
                pagination={false}
                size="small"
                locale={{ emptyText: '没有慢查询' }}
              />
            </>
          ),
        },
        {
          key: 'editor',
          label: 'SQL 编辑器',
          children: (
            <div>
              <div style={{ border: '1px solid #d9d9d9', borderRadius: 8, marginBottom: 12, overflow: 'hidden' }}>
                <Editor
                  height="300px"
                  language="sql"
                  theme="vs-dark"
                  value={sql}
                  onChange={(v) => setSql(v || '')}
                  options={{
                    minimap: { enabled: false },
                    fontSize: 14,
                    lineNumbers: 'on',
                    scrollBeyondLastLine: false,
                    automaticLayout: true,
                  }}
                />
              </div>
              <div style={{ marginBottom: 12 }}>
                <Space>
                  <Button type="primary" icon={<PlayCircleOutlined />} onClick={handleExecute} loading={executing}>
                    执行查询
                  </Button>
                  <Button onClick={() => setSql('')}>清空</Button>
                </Space>
              </div>
              {queryResult && (
                <Card title="查询结果" size="small">
                  {queryResult.error ? (
                    <div style={{ color: 'red' }}>{queryResult.error}</div>
                  ) : (
                    <Table
                      rowKey={(_, i) => String(i)}
                      columns={resultColumns}
                      dataSource={queryResult.rows || []}
                      pagination={{ pageSize: 20 }}
                      size="small"
                      scroll={{ x: true }}
                    />
                  )}
                </Card>
              )}
            </div>
          ),
        },
      ]} />
    </div>
  );
};

export default QueryManage;
