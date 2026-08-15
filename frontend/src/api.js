const BASE_URL = '/api/v1';

export function getToken() {
  return localStorage.getItem('admin_token') || 'admin-token-0000000000000001';
}

export function setToken(token) {
  localStorage.setItem('admin_token', token);
}

async function request(path, options = {}) {
  const token = getToken();
  const headers = {
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${token}`,
    ...(options.headers || {}),
  };

  try {
    const res = await fetch(`${BASE_URL}${path}`, {
      ...options,
      headers,
    });

    const text = await res.text();
    let data = {};
    try {
      data = text ? JSON.parse(text) : {};
    } catch (e) {
      data = {};
    }

    if (!res.ok || data.success === false) {
      throw new Error(data.message || `HTTP ${res.status}`);
    }

    return data.data !== undefined ? data.data : data;
  } catch (e) {
    throw e;
  }
}

export const api = {
  listBusinessKeys: () => request('/admin/business'),
  getBusinessKey: (key) => request(`/admin/business/${encodeURIComponent(key)}`),
  createBusinessKey: (params) => request('/admin/business', { method: 'POST', body: JSON.stringify(params) }),
  updateBusinessKey: (key, params) => request(`/admin/business/${encodeURIComponent(key)}`, { method: 'PUT', body: JSON.stringify(params) }),
  disableBusinessKey: (key) => request(`/admin/business/${encodeURIComponent(key)}/disable`, { method: 'POST' }),
  enableBusinessKey: (key) => request(`/admin/business/${encodeURIComponent(key)}/enable`, { method: 'POST' }),
  listTokens: (key) => request(`/admin/business/${encodeURIComponent(key)}/tokens`),
  createToken: (key, params) => request(`/admin/business/${encodeURIComponent(key)}/tokens`, { method: 'POST', body: JSON.stringify(params) }),
  revokeToken: (token) => request(`/admin/tokens/${encodeURIComponent(token)}/revoke`, { method: 'POST' }),
  listNodes: () => request('/admin/nodes'),
  recycleWorker: (id) => request(`/admin/nodes/${id}/recycle`, { method: 'POST' }),
  getQPS: (key) => request(`/admin/monitor/qps/${encodeURIComponent(key)}`),
  getAllQPS: () => request('/admin/monitor/qps-all'),
  getSegmentUsage: (nodeIP) => request(`/admin/monitor/segment-usage/${encodeURIComponent(nodeIP)}`),
  getBufferSwitches: () => request('/admin/monitor/buffer-switches'),
  getClockRollbacks: () => request('/admin/monitor/clock-rollbacks'),
  getAlerts: () => request('/admin/monitor/alerts'),
  getBufferStatus: (key) => request(`/admin/monitor/buffer-status/${encodeURIComponent(key)}`),
  getQuotaUsage: (key) => request(`/admin/monitor/quota-usage/${encodeURIComponent(key)}`),
  getAllQuotaUsage: () => request('/admin/monitor/quota-usage'),
  listRecyclePools: () => request('/admin/recycle-pool'),
  getRecyclePool: (key) => request(`/admin/recycle-pool/${encodeURIComponent(key)}`),
  clearRecyclePool: (key) => request(`/admin/recycle-pool/${encodeURIComponent(key)}/clear`, { method: 'POST' }),
  recycleIDs: (key, ids) => request(`/recycle/${encodeURIComponent(key)}`, { method: 'POST', body: JSON.stringify({ ids }) }),
  listAuditLogs: (params = {}) => {
    const q = new URLSearchParams();
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') q.set(k, v);
    });
    return request(`/admin/audit-logs?${q.toString()}`);
  },
  generateID: (key) => request(`/id/${encodeURIComponent(key)}`),
  decodeID: (id) => request(`/decode/${id}`),
  listAlerts24h: () => request('/admin/analysis/alerts'),
  getAlertStats: () => request('/admin/analysis/alerts/stats'),
  listUnacknowledgedAlerts: () => request('/admin/analysis/alerts/unack'),
  acknowledgeAlert: (id) => request(`/admin/analysis/alerts/${id}/ack`, { method: 'POST' }),
  getRateData24h: (key) => request(`/admin/analysis/rate/${encodeURIComponent(key)}`),
  getSegmentHealth: () => request('/admin/analysis/segment-health'),
};
