import React, { useState } from 'react';
import {
  Card, Table, Tag, Button, Select, Space, Drawer, Descriptions, Divider, Alert, Spin, message, Row, Col,
} from 'antd';
import {
  PlayCircleOutlined, BugOutlined, CheckCircleOutlined, ExclamationCircleOutlined,
} from '@ant-design/icons';
import { useInspectFindings, useInspectRules, inspectAPI, getCachedClusterId } from '../../services/api';

const SQLInspect: React.FC = () => {
  const [filters, setFilters] = useState<Record<string, any>>({});
  const { data: findings, mutate, error } = useInspectFindings(filters);
  const { data: rules } = useInspectRules();
  const [selectedFinding, setSelectedFinding] = useState<any>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [running, setRunning] = useState(false);

  const handleRunInspection = async () => {
    try {
      setRunning(true);
      await inspectAPI.run(getCachedClusterId());
      message.success('巡检已启动');
      mutate();
    } catch (e: any) {
      message.error(e.message || '巡检启动失败');
    } finally {
      setRunning(false);
    }
  };

  const handleStatusChange = async (id: string, status: string) => {
    try {
      await inspectAPI.updateFinding(getCachedClusterId(), Number(id), status);
      message.success('状态已更新');
      mutate();
      if (drawerOpen) {
        setSelectedFinding({ ...selectedFinding, status });
      }
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const severityIcon = (severity: string) => {
    switch (severity) {
      case 'critical': return <ExclamationCircleOutlined style={{ color: '#ff4d4f', fontSize: 18 }} />;
      case 'high': return <ExclamationCircleOutlined style={{ color: '#fa8c16', fontSize: 18 }} />;
      case 'medium': return <BugOutlined style={{ color: '#fadb14', fontSize: 18 }} />;
      case 'low': return <CheckCircleOutlined style={{ color: '#52c41a', fontSize: 18 }} />;
      default: return <BugOutlined style={{ color: '#999', fontSize: 18 }} />;
    }
  };

  const columns = [
    {
      title: '严重级别', dataIndex: 'severity', key: 'severity', width: 100,
      render: (v: string) => (
        <Space>{severityIcon(v)} <Tag color={v === 'critical' ? 'red' : v === 'high' ? 'orange' : v === 'medium' ? 'gold' : 'blue'}>{v?.toUpperCase()}</Tag></Space>
      ),
    },
    { title: '规则名称', dataIndex: 'rule_name', key: 'rule_name', width: 180 },
    { title: '查询预览', dataIndex: 'query_preview', key: 'query_preview', ellipsis: true },
    { title: '用户', dataIndex: 'user', key: 'user', width: 100 },
    { title: '数据库', dataIndex: 'database', key: 'database', width: 120 },
    { title: '发现时间', dataIndex: 'detected_at', key: 'detected_at', width: 180 },
    {
      title: '状态', dataIndex: 'status', key: 'status', width: 100,
      render: (v: string) => {
        const map: Record<string, { color: string; text: string }> = {
          open: { color: 'red', text: '待处理' },
          acknowledged: { color: 'orange', text: '已确认' },
          resolved: { color: 'green', text: '已解决' },
        };
        const info = map[v] || { color: 'default', text: v || '未知' };
        return <Tag color={info.color}>{info.text}</Tag>;
      },
    },
    {
      title: '操作', key: 'action', width: 80,
      render: (_: any, r: any) => <a onClick={() => { setSelectedFinding(r); setDrawerOpen(true); }}>详情</a>,
    },
  ];

  return (
    <div>
      <div style={{ marginBottom: 16, display: 'flex', justifyContent: 'space-between' }}>
        <Space>
          <Button type="primary" icon={<PlayCircleOutlined />} onClick={handleRunInspection} loading={running}>
            运行巡检
          </Button>
          <Select
            placeholder="严重级别"
            allowClear
            style={{ width: 130 }}
            onChange={(v) => setFilters({ ...filters, severity: v })}
            options={[
              { label: '严重 (Critical)', value: 'critical' },
              { label: '高 (High)', value: 'high' },
              { label: '中 (Medium)', value: 'medium' },
              { label: '低 (Low)', value: 'low' },
            ]}
          />
          <Select
            placeholder="规则筛选"
            allowClear
            style={{ width: 200 }}
            onChange={(v) => setFilters({ ...filters, rule: v })}
            options={(rules || []).map((r: any) => ({ label: r.name, value: r.id }))}
          />
          <Select
            placeholder="状态筛选"
            allowClear
            style={{ width: 130 }}
            onChange={(v) => setFilters({ ...filters, status: v })}
            options={[
              { label: '待处理', value: 'open' },
              { label: '已确认', value: 'acknowledged' },
              { label: '已解决', value: 'resolved' },
            ]}
          />
        </Space>
      </div>

      {error && <Alert type="error" message="加载失败" description={String(error)} style={{ marginBottom: 16 }} />}

      <Table
        rowKey="id"
        columns={columns}
        dataSource={findings || []}
        loading={!findings && !error}
        pagination={{ pageSize: 15 }}
      />

      <Drawer
        title="巡检发现详情"
        width={700}
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        extra={
          selectedFinding?.status === 'open' ? (
            <Space>
              <Button onClick={() => handleStatusChange(selectedFinding.id, 'acknowledged')}>确认</Button>
              <Button type="primary" onClick={() => handleStatusChange(selectedFinding.id, 'resolved')}>标记已解决</Button>
            </Space>
          ) : null
        }
      >
        {selectedFinding && (
          <>
            <Descriptions column={2} size="small">
              <Descriptions.Item label="严重级别">
                <Space>{severityIcon(selectedFinding.severity)} {selectedFinding.severity?.toUpperCase()}</Space>
              </Descriptions.Item>
              <Descriptions.Item label="规则">{selectedFinding.rule_name}</Descriptions.Item>
              <Descriptions.Item label="用户">{selectedFinding.user}</Descriptions.Item>
              <Descriptions.Item label="数据库">{selectedFinding.database}</Descriptions.Item>
              <Descriptions.Item label="发现时间" span={2}>{selectedFinding.detected_at}</Descriptions.Item>
            </Descriptions>

            <Divider orientation="left">问题描述</Divider>
            <Card size="small" style={{ background: '#fff2f0', marginBottom: 16 }}>
              <pre style={{ whiteSpace: 'pre-wrap', margin: 0 }}>{selectedFinding.problem_analysis || '暂无分析'}</pre>
            </Card>

            <Divider orientation="left">优化建议</Divider>
            <Card size="small" style={{ background: '#f6ffed', marginBottom: 16 }}>
              <pre style={{ whiteSpace: 'pre-wrap', margin: 0 }}>{selectedFinding.suggestion || '暂无建议'}</pre>
            </Card>

            {selectedFinding.original_query && selectedFinding.optimized_query && (
              <>
                <Divider orientation="left">SQL 对比</Divider>
                <Row gutter={16}>
                  <Col span={12}>
                    <Card title="优化前" size="small" style={{ background: '#fff2f0' }}>
                      <pre style={{ whiteSpace: 'pre-wrap', fontSize: 12, margin: 0 }}>{selectedFinding.original_query}</pre>
                    </Card>
                  </Col>
                  <Col span={12}>
                    <Card title="优化后" size="small" style={{ background: '#f6ffed' }}>
                      <pre style={{ whiteSpace: 'pre-wrap', fontSize: 12, margin: 0 }}>{selectedFinding.optimized_query}</pre>
                    </Card>
                  </Col>
                </Row>
              </>
            )}
          </>
        )}
      </Drawer>
    </div>
  );
};

export default SQLInspect;
