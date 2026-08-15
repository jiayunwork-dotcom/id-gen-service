import React, { useState, useEffect, useMemo } from 'react';
import { LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip, Legend, ResponsiveContainer } from 'recharts';
import { api } from '../api.js';

const COLORS = ['#3730a3', '#059669', '#dc2626', '#d97706', '#7c3aed', '#0891b2', '#be185d', '#16a34a'];

export default function Dashboard() {
  const [qpsData, setQPSData] = useState({});
  const [businessKeys, setBusinessKeys] = useState([]);
  const [bufferSwitches, setBufferSwitches] = useState({});
  const [clockRollbacks, setClockRollbacks] = useState({});
  const [alerts, setAlerts] = useState([]);
  const [quotaUsage, setQuotaUsage] = useState([]);
  const [loading, setLoading] = useState(true);
  const [selectedKeys, setSelectedKeys] = useState([]);

  const loadData = async () => {
    try {
      setLoading(true);
      const [keys, qps, bs, cr, al, qu] = await Promise.all([
        api.listBusinessKeys().catch(() => []),
        api.getAllQPS().catch(() => ({})),
        api.getBufferSwitches().catch(() => ({})),
        api.getClockRollbacks().catch(() => ({})),
        api.getAlerts().catch(() => ([])),
        api.getAllQuotaUsage().catch(() => ([])),
      ]);
      const safeKeys = Array.isArray(keys) ? keys : [];
      setBusinessKeys(safeKeys);
      setQPSData(qps && typeof qps === 'object' ? qps : {});
      setBufferSwitches(bs && typeof bs === 'object' ? bs : {});
      setClockRollbacks(cr && typeof cr === 'object' ? cr : {});
      setAlerts(Array.isArray(al) ? al : []);
      setQuotaUsage(Array.isArray(qu) ? qu : []);
      if (selectedKeys.length === 0 && safeKeys.length > 0) {
        setSelectedKeys(safeKeys.slice(0, 5).map(k => k && k.business_key).filter(Boolean));
      }
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadData();
    const timer = setInterval(loadData, 60000);
    return () => clearInterval(timer);
  }, []);

  const chartData = useMemo(() => {
    if (!qpsData || typeof qpsData !== 'object' || selectedKeys.length === 0) return [];
    const timestamps = new Set();
    selectedKeys.forEach(k => {
      const arr = Array.isArray(qpsData[k]) ? qpsData[k] : [];
      arr.forEach(p => {
        if (p && p.datetime) timestamps.add(p.datetime);
      });
    });
    const sorted = Array.from(timestamps).sort();
    return sorted.map(dt => {
      const row = { datetime: dt };
      selectedKeys.forEach(k => {
        const arr = Array.isArray(qpsData[k]) ? qpsData[k] : [];
        const point = arr.find(p => p && p.datetime === dt);
        row[k] = point ? (point.qps || 0) : 0;
      });
      return row;
    });
  }, [qpsData, selectedKeys]);

  const totalQPS = useMemo(() => {
    let total = 0;
    if (qpsData && typeof qpsData === 'object') {
      Object.values(qpsData).forEach(arr => {
        if (Array.isArray(arr)) {
          arr.forEach(p => total += ((p && p.qps) || 0));
        }
      });
    }
    return total;
  }, [qpsData]);

  const totalSwitches = bufferSwitches && typeof bufferSwitches === 'object'
    ? Object.values(bufferSwitches).reduce((s, v) => s + Number(v || 0), 0)
    : 0;
  const totalRollbacks = clockRollbacks && typeof clockRollbacks === 'object'
    ? Object.values(clockRollbacks).reduce((s, v) => s + Number(v || 0), 0)
    : 0;

  const overEstimateKeys = Array.isArray(businessKeys) ? businessKeys.filter(k => {
    if (!k || !k.daily_estimate) return false;
    const avgPerMin = k.daily_estimate / 1440;
    const arr = Array.isArray(qpsData?.[k.business_key]) ? qpsData[k.business_key] : [];
    return arr.some(p => p && p.qps > avgPerMin * 3);
  }) : [];

  return (
    <div>
      <div className="page-title">
        <span>📊 监控Dashboard</span>
        <button className="btn btn-secondary btn-sm" onClick={loadData}>🔄 刷新</button>
      </div>

      <div className="stats-grid">
        <div className="stat-card">
          <div className="stat-label">业务Key总数</div>
          <div className="stat-value">{businessKeys.length}</div>
        </div>
        <div className="stat-card green">
          <div className="stat-label">近1小时总QPS</div>
          <div className="stat-value">{totalQPS.toLocaleString()}</div>
        </div>
        <div className="stat-card orange">
          <div className="stat-label">号段Buffer切换次数</div>
          <div className="stat-value">{totalSwitches}</div>
        </div>
        <div className="stat-card red">
          <div className="stat-label">时钟回拨事件</div>
          <div className="stat-value">{totalRollbacks}</div>
        </div>
      </div>

      {alerts.length > 0 && (
        <div className="card">
          <div className="card-title" style={{ color: '#dc2626' }}>
            ⚠️ 告警信息 ({alerts.length}条)
          </div>
          <div style={{ maxHeight: 160, overflow: 'auto' }}>
            {alerts.slice(-10).map((a, i) => (
              <div key={i} className="alert alert-danger" style={{ marginBottom: 6 }}>
                {a}
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="chart-container">
        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12, alignItems: 'center' }}>
          <div className="card-title" style={{ marginBottom: 0 }}>近1小时各业务QPS曲线（每分钟）</div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', maxWidth: '70%', justifyContent: 'flex-end' }}>
            {Array.isArray(businessKeys) && businessKeys.map(k => {
              if (!k || !k.business_key) return null;
              const isAlert = Array.isArray(overEstimateKeys) && overEstimateKeys.some(o => o && o.business_key === k.business_key);
              return (
                <button
                  key={k.business_key}
                  className={`btn btn-sm ${selectedKeys.includes(k.business_key) ? 'btn-primary' : 'btn-secondary'}`}
                  onClick={() => {
                    setSelectedKeys(prev =>
                      prev.includes(k.business_key)
                        ? prev.filter(x => x !== k.business_key)
                        : [...prev, k.business_key]
                    );
                  }}
                  style={isAlert ? { border: '2px solid #dc2626' } : {}}
                >
                  {k.business_key}
                  {isAlert && <span className="badge-alert" style={{ marginLeft: 4 }}>超量</span>}
                </button>
              );
            })}
          </div>
        </div>
        <div style={{ width: '100%', height: 360 }}>
          {loading ? (
            <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
          ) : chartData.length === 0 ? (
            <div className="empty-state"><div className="empty-state-icon">📈</div>暂无数据，请选择业务Key</div>
          ) : (
            <ResponsiveContainer>
              <LineChart data={chartData} margin={{ top: 10, right: 30, left: 0, bottom: 10 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#e5e7eb" />
                <XAxis dataKey="datetime" tick={{ fontSize: 11 }} interval="preserveStartEnd" />
                <YAxis tick={{ fontSize: 11 }} />
                <Tooltip />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                {selectedKeys.map((k, i) => (
                  <Line
                    key={k}
                    type="monotone"
                    dataKey={k}
                    stroke={COLORS[i % COLORS.length]}
                    strokeWidth={2}
                    dot={false}
                  />
                ))}
              </LineChart>
            </ResponsiveContainer>
          )}
        </div>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 16 }}>
        <div className="chart-container">
          <div className="card-title">号段Buffer切换统计</div>
          <div style={{ maxHeight: 240, overflow: 'auto' }}>
            {!bufferSwitches || typeof bufferSwitches !== 'object' || Object.keys(bufferSwitches).length === 0 ? (
              <div className="empty-state"><div className="empty-state-icon">🔄</div>暂无切换记录</div>
            ) : (
              <table>
                <thead><tr><th>节点:时间桶</th><th>切换次数</th></tr></thead>
                <tbody>
                  {Object.entries(bufferSwitches).map(([k, v]) => (
                    <tr key={k}><td>{k}</td><td><span className="tag tag-orange">{v}</span></td></tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
        <div className="chart-container">
          <div className="card-title">时钟回拨事件</div>
          <div style={{ maxHeight: 240, overflow: 'auto' }}>
            {!clockRollbacks || typeof clockRollbacks !== 'object' || Object.keys(clockRollbacks).length === 0 ? (
              <div className="empty-state"><div className="empty-state-icon">✅</div>暂无回拨事件</div>
            ) : (
              <table>
                <thead><tr><th>节点:时间桶</th><th>回拨次数</th></tr></thead>
                <tbody>
                  {Object.entries(clockRollbacks).map(([k, v]) => (
                    <tr key={k}><td>{k}</td><td><span className="tag tag-red">{v}</span></td></tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      </div>

      <div className="chart-container" style={{ marginTop: 16 }}>
        <div className="card-title">今日配额使用情况</div>
        {!Array.isArray(quotaUsage) || quotaUsage.length === 0 ? (
          <div className="empty-state"><div className="empty-state-icon">📊</div>暂无配额数据</div>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
            {quotaUsage.filter(q => q && q.daily_quota > 0).map(q => {
              const pct = Math.min(q.percentage || 0, 100);
              let barColor = '#10b981';
              if (pct >= 100) barColor = '#dc2626';
              else if (pct >= 80) barColor = '#f59e0b';
              return (
                <div key={q.business_key} style={{ padding: 12, background: '#f9fafb', borderRadius: 6 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6, fontSize: 13 }}>
                    <span style={{ fontWeight: 600 }}>{q.business_key}</span>
                    <span style={{ color: '#6b7280' }}>
                      {q.used.toLocaleString()} / {q.daily_quota.toLocaleString()} ({pct.toFixed(1)}%)
                    </span>
                  </div>
                  <div style={{ height: 8, background: '#e5e7eb', borderRadius: 4, overflow: 'hidden' }}>
                    <div style={{ width: `${pct}%`, height: '100%', background: barColor, transition: 'width 0.3s' }} />
                  </div>
                </div>
              );
            })}
            {quotaUsage.filter(q => q.daily_quota > 0).length === 0 && (
              <div style={{ gridColumn: '1 / -1', textAlign: 'center', color: '#6b7280', padding: 20 }}>
                暂无设置配额的业务Key
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
