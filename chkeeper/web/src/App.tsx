import React from 'react';
import { Routes, Route, Navigate, useNavigate, useLocation } from 'react-router-dom';
import { ProLayout } from '@ant-design/pro-components';
import {
  DashboardOutlined,
  ClusterOutlined,
  ExpandOutlined,
  AuditOutlined,
  SafetyCertificateOutlined,
  SwapOutlined,
  MonitorOutlined,
  SearchOutlined,
  CloudUploadOutlined,
  AlertOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import Dashboard from './pages/Dashboard';
import ClusterList from './pages/ClusterList';
import ClusterDetail from './pages/ClusterDetail';
import SQLInspect from './pages/SQLInspect';
import Workload from './pages/Workload';
import Rebalance from './pages/Rebalance';
import Monitor from './pages/Monitor';
import QueryManage from './pages/QueryManage';
import Backup from './pages/Backup';
import AlertManagement from './pages/AlertManagement';
import ConfigManagement from './pages/ConfigManagement';

const menuRoute = {
  routes: [
    { path: '/dashboard', name: '仪表盘', icon: <DashboardOutlined /> },
    { path: '/cluster', name: '集群管理', icon: <ClusterOutlined /> },
    { path: '/scale', name: '扩容管理', icon: <ExpandOutlined /> },
    { path: '/inspect', name: 'SQL 巡检', icon: <AuditOutlined /> },
    { path: '/workload', name: '资源隔离', icon: <SafetyCertificateOutlined /> },
    { path: '/rebalance', name: '数据均衡', icon: <SwapOutlined /> },
    { path: '/monitor', name: '监控面板', icon: <MonitorOutlined /> },
    { path: '/query', name: '查询管理', icon: <SearchOutlined /> },
    { path: '/backup', name: '备份恢复', icon: <CloudUploadOutlined /> },
    { path: '/alert', name: '告警管理', icon: <AlertOutlined /> },
    { path: '/config', name: '配置管理', icon: <SettingOutlined /> },
  ],
};

const PlaceHolder: React.FC<{ title: string }> = ({ title }) => (
  <div style={{ padding: 24 }}>
    <h2>{title}</h2>
    <p style={{ color: '#999' }}>功能开发中...</p>
  </div>
);

const App: React.FC = () => {
  const navigate = useNavigate();
  const location = useLocation();

  return (
    <ProLayout
      title="CHKeeper"
      logo={false}
      layout="mix"
      fixSiderbar
      route={menuRoute}
      location={{ pathname: location.pathname }}
      menuItemRender={(item, dom) => (
        <div onClick={() => item.path && navigate(item.path)}>{dom}</div>
      )}
      token={{ header: { colorBgHeader: '#001529' } }}
    >
      <Routes>
        <Route path="/" element={<Navigate to="/dashboard" replace />} />
        <Route path="/dashboard" element={<Dashboard />} />
        <Route path="/cluster" element={<ClusterList />} />
        <Route path="/cluster/:id" element={<ClusterDetail />} />
        <Route path="/scale" element={<ClusterDetail tab="scale" />} />
        <Route path="/inspect" element={<SQLInspect />} />
        <Route path="/workload" element={<Workload />} />
        <Route path="/rebalance" element={<Rebalance />} />
        <Route path="/monitor" element={<Monitor />} />
        <Route path="/query" element={<QueryManage />} />
        <Route path="/backup" element={<Backup />} />
        <Route path="/alert" element={<AlertManagement />} />
        <Route path="/config" element={<ConfigManagement />} />
      </Routes>
    </ProLayout>
  );
};

export default App;
