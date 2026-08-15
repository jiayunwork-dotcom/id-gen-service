import React, { useState, useEffect } from 'react';
import { api } from '../api.js';

const ACTIONS = [
  { value: '', label: '全部操作' },
  { value: 'create', label: '创建' },
  { value: 'update', label: '更新' },
  { value: 'disable', label: '禁用' },
  { value: 'enable', label: '启用' },
  { value: 'create_token', label: '创建Token' },
  { value: 'revoke_token', label: '吊销Token' },
  { value: 'recycle', label: '回收' },
];

const TARGET_TYPES = [
  { value: '', label: '全部类型' },
  { value: 'business_key', label: '业务Key' },
  { value: 'token', label: 'API Token' },
  { value: 'worker_id', label: 'WorkerID' },
];

export default function AuditLogs() {
  const [logs, setLogs] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(0);
  const [pageSize] = useState(50);
  const [filters, setFilters] = useState({
    target_type: '',
    target_key: '',
    action: '',
    start: '',
    end: '',
  });
  const [showDetail, setShowDetail] = useState(null);

  const loadLogs = async () => {
    setLoading(true);
    try {
      const params = {
        ...filters,
        limit: pageSize,
        offset: page * pageSize,
      };
      if (filters.start) params.start = new Date(filters.start).toISOString();
      if (filters.end) params.end = new Date(filters.end).toISOString();
      const data = await api.listAuditLogs(params);
      setLogs(data.list || []);
      setTotal(data.total || 0);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadLogs(); }, [page]);

  const totalPages = Math.ceil(total / pageSize);

  const renderValue = (v) => {
    if (!v) return '-';
    try {
      const parsed = JSON.parse(v);
      return (
        <div className="json-preview" style={{ maxWidth: 320, maxHeight: 80 }}>
          {JSON.stringify(parsed, null, 2)}
        </div>
      );
    } catch {
      return v;
    }
  };

  return (
    <div>
      <div className="page-title">
        <span>📋 操作审计日志</span>
      </div>

      <div className="card">
        <div className="card-title">筛选条件</div>
        <div className="filter-bar">
          <div className="form-group" style={{ minWidth: 160 }}>
            <label>目标类型</label>
            <select
              value={filters.target_type}
              onChange={e => setFilters({ ...filters, target_type: e.target.value })}
            >
              {TARGET_TYPES.map(t => <option key={t.value} value={t.value}>{t.label}</option>)}
            </select>
          </div>
          <div className="form-group" style={{ minWidth: 140 }}>
            <label>操作类型</label>
            <select
              value={filters.action}
              onChange={e => setFilters({ ...filters, action: e.target.value })}
            >
              {ACTIONS.map(t => <option key={t.value} value={t.value}>{t.label}</option>)}
            </select>
          </div>
          <div className="form-group" style={{ minWidth: 200 }}>
            <label>目标关键字</label>
            <input
              type="text"
              placeholder="搜索业务Key/Token等"
              value={filters.target_key}
              onChange={e => setFilters({ ...filters, target_key: e.target.value })}
            />
          </div>
          <div className="form-group" style={{ minWidth: 170 }}>
            <label>开始时间</label>
            <input
              type="datetime-local"
              value={filters.start}
              onChange={e => setFilters({ ...filters, start: e.target.value })}
            />
          </div>
          <div className="form-group" style={{ minWidth: 170 }}>
            <label>结束时间</label>
            <input
              type="datetime-local"
              value={filters.end}
              onChange={e => setFilters({ ...filters, end: e.target.value })}
            />
          </div>
          <div className="form-group" style={{ minWidth: 100 }}>
            <button className="btn btn-primary" onClick={() => { setPage(0); loadLogs(); }}>查询</button>
          </div>
          <div className="form-group" style={{ minWidth: 100 }}>
            <button className="btn btn-secondary" onClick={() => {
              setFilters({ target_type: '', target_key: '', action: '', start: '', end: '' });
              setPage(0);
              setTimeout(loadLogs, 0);
            }}>重置</button>
          </div>
        </div>
      </div>

      <div className="card">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
          <div className="card-title" style={{ marginBottom: 0 }}>日志列表 (共 {total} 条)</div>
        </div>
        {loading ? (
          <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
        ) : logs.length === 0 ? (
          <div className="empty-state"><div className="empty-state-icon">📋</div>暂无日志</div>
        ) : (
          <>
            <table>
              <thead>
                <tr>
                  <th>时间</th>
                  <th>操作人</th>
                  <th>操作</th>
                  <th>目标类型</th>
                  <th>目标</th>
                  <th>变更摘要</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {logs.map(l => (
                  <tr key={l.id}>
                    <td style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
                      {new Date(l.created_at).toLocaleString('zh-CN')}
                    </td>
                    <td style={{ fontWeight: 500 }}>{l.operator}</td>
                    <td>
                      <span className={`tag ${
                        l.action === 'create' ? 'tag-blue' :
                        l.action === 'update' ? 'tag-orange' :
                        l.action === 'disable' || l.action === 'revoke_token' || l.action === 'recycle' ? 'tag-red' :
                        l.action === 'enable' ? 'tag-green' : 'tag-gray'
                      }`}>
                        {ACTIONS.find(a => a.value === l.action)?.label || l.action}
                      </span>
                    </td>
                    <td>{TARGET_TYPES.find(t => t.value === l.target_type)?.label || l.target_type}</td>
                    <td style={{ maxWidth: 180, overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      <code style={{ fontSize: 12 }}>{l.target_key}</code>
                    </td>
                    <td style={{ color: '#6b7280', fontSize: 13 }}>{l.change_summary || '-'}</td>
                    <td>
                      <button
                        className="btn btn-sm btn-secondary"
                        onClick={() => setShowDetail(l)}
                      >详情</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="pagination">
              <span>第 {page + 1} / {totalPages || 1} 页</span>
              <button disabled={page <= 0} onClick={() => setPage(p => p - 1)}>上一页</button>
              <button disabled={page + 1 >= totalPages} onClick={() => setPage(p => p + 1)}>下一页</button>
            </div>
          </>
        )}
      </div>

      {showDetail && (
        <div className="modal-mask" onClick={() => setShowDetail(null)}>
          <div className="modal" style={{ width: 640 }} onClick={e => e.stopPropagation()}>
            <div className="modal-header">
              <h3>日志详情 #{showDetail.id}</h3>
              <button className="modal-close" onClick={() => setShowDetail(null)}>✕</button>
            </div>
            <div className="modal-body">
              <div className="form-row">
                <div className="form-group">
                  <label>操作时间</label>
                  <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6 }}>
                    {new Date(showDetail.created_at).toLocaleString('zh-CN')}
                  </div>
                </div>
                <div className="form-group">
                  <label>操作人</label>
                  <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6 }}>
                    {showDetail.operator}
                  </div>
                </div>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>操作类型</label>
                  <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6 }}>
                    {ACTIONS.find(a => a.value === showDetail.action)?.label || showDetail.action}
                  </div>
                </div>
                <div className="form-group">
                  <label>目标类型</label>
                  <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6 }}>
                    {TARGET_TYPES.find(t => t.value === showDetail.target_type)?.label || showDetail.target_type}
                  </div>
                </div>
              </div>
              <div className="form-group" style={{ marginBottom: 16 }}>
                <label>目标Key</label>
                <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6, fontFamily: 'monospace' }}>
                  {showDetail.target_key}
                </div>
              </div>
              <div className="form-group" style={{ marginBottom: 16 }}>
                <label>变更摘要</label>
                <div style={{ padding: '8px 12px', background: '#f9fafb', borderRadius: 6 }}>
                  {showDetail.change_summary || '-'}
                </div>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>变更前 (old_value)</label>
                  {renderValue(showDetail.old_value)}
                </div>
                <div className="form-group">
                  <label>变更后 (new_value)</label>
                  {renderValue(showDetail.new_value)}
                </div>
              </div>
            </div>
            <div className="modal-footer">
              <button className="btn btn-secondary" onClick={() => setShowDetail(null)}>关闭</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
