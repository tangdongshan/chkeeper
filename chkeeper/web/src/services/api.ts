import useSWR, { mutate as globalMutate } from 'swr';
import { useState, useEffect } from 'react';

const API_BASE = '/api/v1';

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const resp = await fetch(`${API_BASE}${url}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  const json = await resp.json();
  if (!resp.ok) throw new Error(json.error || `HTTP ${resp.status}`);
  return json.data as T;
}

// ========== SWR fetchers ==========

async function fetcher<T>(url: string): Promise<T> {
  const resp = await fetch(`${API_BASE}${url}`, {
    headers: { 'Content-Type': 'application/json' },
  });
  const json = await resp.json();
  if (!resp.ok) throw new Error(json.error || `HTTP ${resp.status}`);
  return json.data as T;
}

// ========== Cluster API ==========

export function useClusters() {
  return useSWR<any[]>('/clusters', fetcher);
}

export function useCluster(id: string | undefined) {
  return useSWR<any>(id ? `/clusters/${id}` : null, fetcher);
}

export function useClusterTopology(id: string | undefined) {
  return useSWR<any>(id ? `/clusters/${id}/topology` : null, fetcher);
}

export const clusterAPI = {
  list: () => request<any[]>('/clusters'),
  get: (id: number) => request<any>(`/clusters/${id}`),
  create: (data: any) => request<any>('/clusters', { method: 'POST', body: JSON.stringify(data) }),
  delete: (id: number) => request<any>(`/clusters/${id}`, { method: 'DELETE' }),
  getStatus: (id: number) => request<any>(`/clusters/${id}/status`),
  getTopology: (id: number) => request<any>(`/clusters/${id}/topology`),
  scaleOut: (id: number, data: any) => request<any>(`/clusters/${id}/scale-out`, { method: 'POST', body: JSON.stringify(data) }),
  scaleUpDisk: (id: number, data: any) => request<any>(`/clusters/${id}/scale-up/disk`, { method: 'POST', body: JSON.stringify(data) }),
  scaleUpMemory: (id: number, data: any) => request<any>(`/clusters/${id}/scale-up/memory`, { method: 'POST', body: JSON.stringify(data) }),
  scaleUpCPU: (id: number, data: any) => request<any>(`/clusters/${id}/scale-up/cpu`, { method: 'POST', body: JSON.stringify(data) }),
  getScaleSuggestions: (id: number) => request<any>(`/clusters/${id}/scale-up/suggestions`),
};

export const scaleAPI = {
  scaleOut: (data: any) => request<any>(`/clusters/${data.cluster_id}/scale-out`, { method: 'POST', body: JSON.stringify(data) }),
  scaleUp: (data: any) => {
    const { cluster_id, disk, memory, cpu_cores, host } = data;
    // Call appropriate scale-up endpoint based on what's provided
    const promises = [];
    if (disk) promises.push(request<any>(`/clusters/${cluster_id}/scale-up/disk`, { method: 'POST', body: JSON.stringify({ disk_size: disk, host }) }));
    if (memory) promises.push(request<any>(`/clusters/${cluster_id}/scale-up/memory`, { method: 'POST', body: JSON.stringify({ max_memory_usage: `${memory}G`, host }) }));
    if (cpu_cores) promises.push(request<any>(`/clusters/${cluster_id}/scale-up/cpu`, { method: 'POST', body: JSON.stringify({ max_thread_pool_size: String(cpu_cores * 8), host }) }));
    return Promise.all(promises);
  },
};

// ========== Inspect API ==========

export function useInspectFindings(params?: Record<string, any>) {
  const id = cachedClusterId || 1;
  const query = params ? '?' + new URLSearchParams(params).toString() : '';
  return useSWR<any[]>(`/clusters/${id}/inspect/findings${query}`, fetcher);
}

export function useInspectRules() {
  const id = cachedClusterId || 1;
  return useSWR<any[]>(`/clusters/${id}/inspect/rules`, fetcher);
}

export const inspectAPI = {
  run: (id: number, mode = 'manual') => request<any>(`/clusters/${id}/inspect/run`, { method: 'POST', body: JSON.stringify({ mode }) }),
  getFindings: (id: number, params?: string) => request<any[]>(`/clusters/${id}/inspect/findings${params ? '?' + params : ''}`),
  getDetail: (clusterId: number, findingId: number) => request<any>(`/clusters/${clusterId}/inspect/findings/${findingId}`),
  updateFinding: (clusterId: number, findingId: number, status: string) =>
    request<any>(`/clusters/${clusterId}/inspect/findings/${findingId}`, { method: 'PUT', body: JSON.stringify({ status }) }),
  getRules: (id: number) => request<any[]>(`/clusters/${id}/inspect/rules`),
  getStats: (id: number) => request<any>(`/clusters/${id}/inspect/stats`),
};

// ========== Query API ==========

export function useRunningQueries(clusterId?: string) {
  const id = clusterId || String(cachedClusterId || 1);
  return useSWR<any[]>(`/clusters/${id}/queries/running`, fetcher);
}

export const queryAPI = {
  getRunning: (id: number) => request<any[]>(`/clusters/${id}/queries/running`),
  getSlow: (id: number) => request<any[]>(`/clusters/${id}/queries/slow`),
  kill: (clusterId: number, queryId: string) => request<any>(`/clusters/${clusterId}/queries/${queryId}/kill`, { method: 'POST' }),
  execute: (id: number, sql: string) => request<any>(`/clusters/${id}/query`, { method: 'POST', body: JSON.stringify({ sql }) }),
};

// ========== Metrics API ==========

export const metricsAPI = {
  get: (id: number) => request<any>(`/clusters/${id}/metrics`),
  getDisks: (id: number) => request<any[]>(`/clusters/${id}/metrics/disks`),
  getReplicas: (id: number) => request<any[]>(`/clusters/${id}/metrics/replicas`),
};

// ========== Rebalance API ==========

export const rebalanceAPI = {
  detect: (id: number) => request<any>(`/clusters/${id}/rebalance/detect`, { method: 'POST' }),
  getSkewReport: (id: number) => request<any>(`/clusters/${id}/rebalance/skew-report`),
  createTask: (id: number, data: any) => request<any>(`/clusters/${id}/rebalance/tasks`, { method: 'POST', body: JSON.stringify(data) }),
  listTasks: (id: number) => request<any[]>(`/clusters/${id}/rebalance/tasks`),
};

// ========== Workload API ==========

export const workloadAPI = {
  getTree: (id: number) => request<any[]>(`/clusters/${id}/workloads/tree`),
  create: (id: number, data: any) => request<any>(`/clusters/${id}/workloads`, { method: 'POST', body: JSON.stringify(data) }),
  update: (clusterId: number, wid: number, data: any) => request<any>(`/clusters/${clusterId}/workloads/${wid}`, { method: 'PUT', body: JSON.stringify(data) }),
};

// ========== Backup API ==========

export function useBackups(clusterId?: string) {
  const id = clusterId || String(cachedClusterId || 1);
  return useSWR<any[]>(`/clusters/${id}/backups`, fetcher);
}

export const backupAPI = {
  list: (id: number) => request<any[]>(`/clusters/${id}/backups`),
  create: (data: any) => request<any>(`/clusters/${data.cluster_id || 1}/backups`, { method: 'POST', body: JSON.stringify(data) }),
  restore: (clusterId: number, backupId: number, data?: any) => request<any>(`/clusters/${clusterId}/backups/${backupId}/restore`, { method: 'POST', body: JSON.stringify(data || {}) }),
  delete: (clusterId: number, backupId: number) => request<any>(`/clusters/${clusterId}/backups/${backupId}`, { method: 'DELETE' }),
};

// ========== Alert API ==========

export const alertAPI = {
  listRules: (id: number) => request<any[]>(`/clusters/${id}/alerts/rules`),
  createRule: (id: number, data: any) => request<any>(`/clusters/${id}/alerts/rules`, { method: 'POST', body: JSON.stringify(data) }),
  listEvents: (id: number) => request<any[]>(`/clusters/${id}/alerts/events`),
};

// ========== Config API ==========

export const configAPI = {
  get: (id: number) => request<any>(`/clusters/${id}/config`),
  listUsers: (id: number) => request<any[]>(`/clusters/${id}/users`),
};

// ========== Current Cluster Hook ==========

let cachedClusterId = 0;

export function getCachedClusterId() { return cachedClusterId; }

export function useCurrentClusterId(): number {
  const [id, setId] = useState(cachedClusterId);

  useEffect(() => {
    if (cachedClusterId > 0) {
      setId(cachedClusterId);
      return;
    }
    fetch(`${API_BASE}/clusters`)
      .then(r => r.json())
      .then(json => {
        const list = json.data || [];
        if (list.length > 0) {
          cachedClusterId = list[0].id;
          setId(list[0].id);
        }
      })
      .catch(() => {});
  }, []);

  return id || 1;
}
