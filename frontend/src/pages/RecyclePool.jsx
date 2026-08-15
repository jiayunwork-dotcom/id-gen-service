import React, { useState, useEffect } from 'react';
import { api } from '../api.js';

export default function RecyclePool() {
  const [pools, setPools] = useState([]);
  const [loading, setLoading] = useState(true);

  const loadData = async () => {
    try {
      setLoading(true);
      const data = await api.listRecyclePools();
      setPools(data || []);
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadData(); }, []);

  const handleClear = async (bizKey) => {
    if (!confirm(`确认清空业务Key [${bizKey}] 的回收池？此操作不可恢复。`)) return;
    try {
      await api.clearRecyclePool(bizKey);
      loadData();
    } catch (e) {
      alert('清空失败: ' + e.message);
    }
  };

  const segmentPools = pools.filter(p => p.strategy === 'segment');
  const totalPoolSize = segmentPools.reduce((s, p) => s + Number(p.pool_size || 0), 0);

  return (
    <div>
      <div className="page-title">
        <span>♻️ ID回收池管理</span>
        <button className="btn btn-secondary btn-sm" onClick={loadData}>🔄 刷新</button>
      </div>

      <div className="stats-grid" style={{ gridTemplateColumns: 'repeat(3, 1fr)' }}>
        <div className="stat-card">
          <div className="stat-label">业务Key总数</div>
          <div className="stat-value">{pools.length}</div>
        </div>
        <div className="stat-card green">
          <div className="stat-label">号段模式Key数</div>
          <div className="stat-value">{segmentPools.length}</div>
        </div>
        <div className="stat-card orange">
          <div className="stat-label">回收池总ID数</div>
          <div className="stat-value">{totalPoolSize.toLocaleString()}</div>
        </div>
      </div>

      <div className="card">
        {loading ? (
          <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
        ) : pools.length === 0 ? (
          <div className="empty-state"><div className="empty-state-icon">📭</div>暂无数据</div>
        ) : (
          <table>
            <thead>
              <tr>
                <th>业务Key</th>
                <th>策略</th>
                <th>回收池数量</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {pools.map(p => (
                <tr key={p.business_key}>
                  <td style={{ fontWeight: 600 }}>{p.business_key}</td>
                  <td>
                    <span className={`tag ${p.strategy === 'segment' ? 'tag-orange' : 'tag-blue'}`}>
                      {p.strategy === 'segment' ? '号段模式' : 'Snowflake'}
                    </span>
                  </td>
                  <td>
                    {p.strategy === 'segment' ? (
                      <span className="tag tag-green">{Number(p.pool_size || 0).toLocaleString()}</span>
                    ) : (
                      <span className="tag tag-gray">不支持</span>
                    )}
                  </td>
                  <td>
                    {p.strategy === 'segment' && (
                      <button
                        className="btn btn-sm btn-danger"
                        onClick={() => handleClear(p.business_key)}
                      >
                        清空回收池
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
