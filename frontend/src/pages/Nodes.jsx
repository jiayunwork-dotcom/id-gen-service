import React, { useState, useEffect } from 'react';
import { api } from '../api.js';

export default function Nodes() {
  const [nodes, setNodes] = useState([]);
  const [loading, setLoading] = useState(true);

  const loadNodes = async () => {
    setLoading(true);
    try {
      const data = await api.listNodes();
      setNodes(data);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadNodes();
    const timer = setInterval(loadNodes, 15000);
    return () => clearInterval(timer);
  }, []);

  const handleRecycle = async (id) => {
    if (!confirm(`确认回收 WorkerID #${id}？回收后该ID可被其他节点重新分配。`)) return;
    try {
      await api.recycleWorker(id);
      loadNodes();
    } catch (e) {
      alert('回收失败: ' + e.message);
    }
  };

  const onlineCount = nodes.filter(n => n.is_online).length;
  const offlineCount = nodes.length - onlineCount;

  return (
    <div>
      <div className="page-title">
        <span>🖥️ 节点状态</span>
        <button className="btn btn-secondary btn-sm" onClick={loadNodes}>🔄 刷新</button>
      </div>

      <div className="stats-grid">
        <div className="stat-card green">
          <div className="stat-label">在线节点</div>
          <div className="stat-value">{onlineCount}</div>
        </div>
        <div className="stat-card gray" style={{ borderLeftColor: '#9ca3af' }}>
          <div className="stat-label">离线节点</div>
          <div className="stat-value">{offlineCount}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">总节点数</div>
          <div className="stat-value">{nodes.length}</div>
        </div>
        <div className="stat-card orange">
          <div className="stat-label">可用WorkerID</div>
          <div className="stat-value">{1024 - nodes.length}</div>
        </div>
      </div>

      <div className="card">
        <div className="card-title">节点列表（自动每15秒刷新）</div>
        {loading ? (
          <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
        ) : nodes.length === 0 ? (
          <div className="empty-state"><div className="empty-state-icon">🖥️</div>暂无注册节点</div>
        ) : (
          <table>
            <thead>
              <tr>
                <th>WorkerID</th>
                <th>节点IP</th>
                <th>注册时间</th>
                <th>上次心跳</th>
                <th>心跳延迟</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {nodes.map(n => {
                const heartbeatAgo = Date.now() - new Date(n.heartbeat_at).getTime();
                const delaySec = Math.floor(heartbeatAgo / 1000);
                const isStale = delaySec > 30;
                return (
                  <tr key={n.worker_id} className={!n.is_online ? 'row-offline' : ''}>
                    <td style={{ fontWeight: 600 }}>
                      #{n.worker_id}
                      {n.worker_id < 100 && <span style={{ fontSize: 11, color: '#9ca3af' }}> (低优先)</span>}
                    </td>
                    <td style={{ fontFamily: 'monospace' }}>{n.node_ip}</td>
                    <td style={{ fontSize: 12 }}>{new Date(n.registered_at).toLocaleString('zh-CN')}</td>
                    <td style={{ fontSize: 12 }}>{new Date(n.heartbeat_at).toLocaleString('zh-CN')}</td>
                    <td>
                      <span className={`tag ${delaySec > 30 ? 'tag-red' : delaySec > 15 ? 'tag-orange' : 'tag-green'}`}>
                        {delaySec < 60 ? `${delaySec}秒前` : `${Math.floor(delaySec / 60)}分${delaySec % 60}秒前`}
                      </span>
                    </td>
                    <td>
                      {n.is_online
                        ? <span className="status-online">● 在线</span>
                        : <span className="status-offline">○ 离线</span>}
                    </td>
                    <td>
                      <div className="action-buttons">
                        <button
                          className="btn btn-sm btn-secondary"
                          onClick={() => handleRecycle(n.worker_id)}
                          disabled={n.is_online && !isStale}
                        >
                          回收
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>

      <div className="card">
        <div className="card-title">💡 说明</div>
        <ul style={{ lineHeight: 1.8, color: '#6b7280', fontSize: 13, paddingLeft: 20 }}>
          <li>WorkerID通过数据库自增分配，范围0-1023</li>
          <li>节点启动时自动注册/复用一个未使用的WorkerID</li>
          <li>节点每10秒心跳续约一次，超过30秒未续约的节点可被回收</li>
          <li>离线/心跳超时的节点显示为灰色，可手动回收其WorkerID</li>
          <li>WorkerID冲突时，后注册的节点会主动让出并重新申请</li>
        </ul>
      </div>
    </div>
  );
}
