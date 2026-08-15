import React, { useState, useEffect, useMemo, useRef } from 'react';
import { api } from '../api.js';

const CHART_COLORS = ['#3730a3', '#059669', '#dc2626', '#d97706', '#7c3aed', '#0891b2', '#be185d', '#16a34a'];

function SVGLineChart({ data, bizKeys, height }) {
  const containerRef = useRef(null);
  const [width, setWidth] = useState(800);
  const [hoverIdx, setHoverIdx] = useState(null);

  useEffect(() => {
    const updateWidth = () => {
      if (containerRef.current) {
        setWidth(containerRef.current.clientWidth || 800);
      }
    };
    updateWidth();
    window.addEventListener('resize', updateWidth);
    return () => window.removeEventListener('resize', updateWidth);
  }, []);

  if (!data || data.length === 0 || bizKeys.length === 0) {
    return (
      <div className="empty-state">
        <div className="empty-state-icon">📈</div>
        暂无数据，请选择业务Key
      </div>
    );
  }

  const padding = { top: 20, right: 20, bottom: 40, left: 60 };
  const chartW = Math.max(200, width - padding.left - padding.right);
  const chartH = height - padding.top - padding.bottom;

  let dataMax = 0;
  bizKeys.forEach(k => {
    data.forEach(p => {
      if (p[k] > dataMax) dataMax = p[k];
    });
  });

  const yTicks = 5;
  let maxVal, yStep;
  if (dataMax === 0) {
    maxVal = 1;
    yStep = 1;
  } else {
    const rawStep = dataMax / yTicks;
    const magnitude = Math.pow(10, Math.floor(Math.log10(rawStep)));
    const residual = rawStep / magnitude;
    let niceStep;
    if (residual <= 1.5) niceStep = magnitude;
    else if (residual <= 3) niceStep = 2 * magnitude;
    else if (residual <= 7) niceStep = 5 * magnitude;
    else niceStep = 10 * magnitude;
    yStep = niceStep;
    maxVal = yStep * yTicks;
    if (maxVal < dataMax) {
      maxVal = yStep * (yTicks + 1);
    }
  }

  const xStep = chartW / (data.length - 1 || 1);

  const getX = (i) => padding.left + i * xStep;
  const getY = (v) => padding.top + chartH - (v / maxVal) * chartH;

  const tickIndices = [];
  const labelStep = Math.max(1, Math.floor(data.length / 8));
  for (let i = 0; i < data.length; i += labelStep) {
    tickIndices.push(i);
  }
  if (data.length > 0 && tickIndices[tickIndices.length - 1] !== data.length - 1) {
    tickIndices.push(data.length - 1);
  }

  const viewBox = `0 0 ${width} ${height}`;

  return (
    <div ref={containerRef} style={{ width: '100%', height: '100%' }}>
      <svg viewBox={viewBox} preserveAspectRatio="none" style={{ display: 'block', width: '100%', height: '100%' }}>
        {[...Array(yTicks + 1)].map((_, i) => {
          const y = padding.top + chartH - (i * yStep / maxVal) * chartH;
          const tickVal = i * yStep;
          const tickLabel = yStep >= 1 ? tickVal.toLocaleString() : tickVal.toFixed(1);
          return (
            <g key={`grid-${i}`}>
              <line x1={padding.left} y1={y} x2={padding.left + chartW} y2={y} stroke="#e5e7eb" strokeDasharray="3 3" />
              <text x={padding.left - 8} y={y + 4} textAnchor="end" fontSize="10" fill="#6b7280">
                {tickLabel}
              </text>
            </g>
          );
        })}

        {tickIndices.map(i => (
          <g key={`xtick-${i}`}>
            <line x1={getX(i)} y1={padding.top + chartH} x2={getX(i)} y2={padding.top + chartH + 4} stroke="#9ca3af" />
            <text x={getX(i)} y={padding.top + chartH + 18} textAnchor="middle" fontSize="10" fill="#6b7280">
              {data[i] && data[i].timeLabel}
            </text>
          </g>
        ))}

        {bizKeys.map((k, ki) => {
          const color = CHART_COLORS[ki % CHART_COLORS.length];
          const points = [];
          data.forEach((p, i) => {
            points.push(`${getX(i)},${getY(p[k] || 0)}`);
          });
          return (
            <g key={`line-group-${k}`}>
              <polyline
                key={`line-${k}`}
                points={points.join(' ')}
                fill="none"
                stroke={color}
                strokeWidth="2"
                vectorEffect="non-scaling-stroke"
              />
              {data.map((p, i) => {
                const v = p[k] || 0;
                if (v === 0 && data.length > 5) return null;
                return (
                  <circle
                    key={`alldot-${k}-${i}`}
                    cx={getX(i)}
                    cy={getY(v)}
                    r={data.length <= 3 ? 4 : 2.5}
                    fill={color}
                    stroke="white"
                    strokeWidth="1.5"
                    vectorEffect="non-scaling-stroke"
                  />
                );
              })}
            </g>
          );
        })}

        {hoverIdx !== null && (
          <g>
            <line
              x1={getX(hoverIdx)}
              y1={padding.top}
              x2={getX(hoverIdx)}
              y2={padding.top + chartH}
              stroke="#9ca3af"
              strokeDasharray="4 4"
              vectorEffect="non-scaling-stroke"
            />
            {bizKeys.map((k, ki) => {
              const color = CHART_COLORS[ki % CHART_COLORS.length];
              const v = data[hoverIdx]?.[k] || 0;
              return (
                <circle
                  key={`dot-${k}`}
                  cx={getX(hoverIdx)}
                  cy={getY(v)}
                  r="4"
                  fill={color}
                  stroke="white"
                  strokeWidth="2"
                  vectorEffect="non-scaling-stroke"
                />
              );
            })}
          </g>
        )}

        <rect
          x={padding.left}
          y={padding.top}
          width={chartW}
          height={chartH}
          fill="transparent"
          onMouseMove={(e) => {
            const svg = e.currentTarget.ownerSVGElement;
            if (!svg) return;
            const ctm = svg.getScreenCTM();
            if (!ctm) return;
            const pt = svg.createSVGPoint();
            pt.x = e.clientX;
            pt.y = e.clientY;
            const svgP = pt.matrixTransform(ctm.inverse());
            const idx = Math.round((svgP.x - padding.left) / xStep);
            const clamped = Math.max(0, Math.min(data.length - 1, idx));
            setHoverIdx(clamped);
          }}
          onMouseLeave={() => setHoverIdx(null)}
        />

        {hoverIdx !== null && (
          <foreignObject
            x={Math.min(getX(hoverIdx) + 10, width - 210)}
            y={padding.top}
            width="200"
            height={bizKeys.length * 22 + 40}
          >
            <div xmlns="http://www.w3.org/1999/xhtml" style={{
              background: 'rgba(17, 24, 39, 0.95)',
              color: 'white',
              padding: '8px 10px',
              borderRadius: 6,
              fontSize: 12,
              fontFamily: 'system-ui, sans-serif',
            }}>
              <div style={{ marginBottom: 6, fontWeight: 600 }}>
                {data[hoverIdx]?.datetime}
              </div>
              {bizKeys.map((k, ki) => (
                <div key={k} style={{ display: 'flex', alignItems: 'center', gap: 6, marginTop: 3 }}>
                  <span style={{ width: 8, height: 8, borderRadius: 4, background: CHART_COLORS[ki % CHART_COLORS.length], display: 'inline-block', flexShrink: 0 }} />
                  <span style={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{k}</span>
                  <span style={{ fontWeight: 600 }}>{data[hoverIdx]?.[k] || 0}</span>
                </div>
              ))}
            </div>
          </foreignObject>
        )}
      </svg>
    </div>
  );
}

export default function AnalysisCenter() {
  const [alertStats, setAlertStats] = useState({ total: 0, warning: 0, critical: 0, unacknowledged: 0 });
  const [alerts, setAlerts] = useState([]);
  const [showAlertList, setShowAlertList] = useState(false);
  const [businessKeys, setBusinessKeys] = useState([]);
  const [selectedBizKey, setSelectedBizKey] = useState(null);
  const [rateData, setRateData] = useState([]);
  const [segmentHealth, setSegmentHealth] = useState([]);
  const [loading, setLoading] = useState(true);

  const loadData = async () => {
    try {
      setLoading(true);
      const [keys, stats, alertsList, health] = await Promise.all([
        api.listBusinessKeys().catch(() => []),
        api.getAlertStats().catch(() => ({ total: 0, warning: 0, critical: 0, unacknowledged: 0 })),
        api.listAlerts24h().catch(() => []),
        api.getSegmentHealth().catch(() => []),
      ]);
      const safeKeys = Array.isArray(keys) ? keys : [];
      setBusinessKeys(safeKeys);
      setAlertStats(stats && typeof stats === 'object' ? stats : { total: 0, warning: 0, critical: 0, unacknowledged: 0 });
      setAlerts(Array.isArray(alertsList) ? alertsList : []);
      setSegmentHealth(Array.isArray(health) ? health : []);
      if (!selectedBizKey && safeKeys.length > 0 && safeKeys[0] && safeKeys[0].business_key) {
        setSelectedBizKey(safeKeys[0].business_key);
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

  useEffect(() => {
    if (selectedBizKey) {
      api.getRateData24h(selectedBizKey).then(data => {
        setRateData(Array.isArray(data) ? data : []);
      }).catch(() => setRateData([]));
    }
  }, [selectedBizKey]);

  const chartData = useMemo(() => {
    if (!rateData || !Array.isArray(rateData) || rateData.length === 0 || !selectedBizKey) return [];
    const sampleRate = Math.max(1, Math.floor(rateData.length / 120));
    const sampled = [];
    for (let i = 0; i < rateData.length; i += sampleRate) {
      const p = rateData[i] || {};
      const timeLabel = p.datetime ? p.datetime.substring(11, 16) : '';
      sampled.push({
        ...p,
        timeLabel,
        [selectedBizKey]: p.count || 0,
      });
    }
    return sampled;
  }, [rateData, selectedBizKey]);

  const handleAcknowledge = async (id) => {
    try {
      await api.acknowledgeAlert(id);
      loadData();
    } catch (e) {
      console.error(e);
    }
  };

  return (
    <div>
      <div className="page-title">
        <span>🔍 分析中心</span>
        <button className="btn btn-secondary btn-sm" onClick={loadData}>🔄 刷新</button>
      </div>

      <div className="stats-grid">
        <div
          className="stat-card"
          style={{ cursor: 'pointer' }}
          onClick={() => setShowAlertList(!showAlertList)}
        >
          <div className="stat-label">24小时告警总数</div>
          <div className="stat-value">{alertStats.total || 0}</div>
          <div style={{ display: 'flex', gap: 12, marginTop: 6, fontSize: 12 }}>
            <span style={{ color: '#d97706' }}>⚠️ {alertStats.warning || 0} warning</span>
            <span style={{ color: '#dc2626' }}>🔴 {alertStats.critical || 0} critical</span>
          </div>
        </div>
        <div className="stat-card orange">
          <div className="stat-label">未确认告警</div>
          <div className="stat-value">{alertStats.unacknowledged || 0}</div>
        </div>
        <div className="stat-card green">
          <div className="stat-label">业务Key数量</div>
          <div className="stat-value">{businessKeys.length}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">号段模式业务</div>
          <div className="stat-value">{segmentHealth.length}</div>
        </div>
      </div>

      {showAlertList && (
        <div className="card">
          <div className="card-title">最近24小时告警列表</div>
          {alerts.length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">✅</div>
              暂无告警记录
            </div>
          ) : (
            <div style={{ maxHeight: 320, overflow: 'auto' }}>
              {alerts.map(a => (
                <div key={a.id} className={`alert ${a.severity === 'critical' ? 'alert-danger' : ''}`}
                  style={a.severity === 'warning' ? { background: '#fffbeb', color: '#b45309', border: '1px solid #fde68a' } : {}}
                >
                  <div style={{ flex: 1 }}>
                    <div style={{ fontWeight: 600, marginBottom: 2 }}>
                      [{a.severity}] [{a.alert_type}] {a.business_key}
                    </div>
                    <div style={{ fontSize: 12, opacity: 0.9 }}>{a.message}</div>
                    <div style={{ fontSize: 11, marginTop: 4, opacity: 0.7 }}>
                      {new Date(a.created_at).toLocaleString('zh-CN')}
                    </div>
                  </div>
                  {!a.acknowledged && (
                    <button className="btn btn-sm btn-success" onClick={() => handleAcknowledge(a.id)}>
                      ✓ 确认
                    </button>
                  )}
                  {a.acknowledged && (
                    <span className="tag tag-green">已确认</span>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      <div className="chart-container">
        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12, alignItems: 'center' }}>
          <div className="card-title" style={{ marginBottom: 0 }}>24小时生成速率时序图（每分钟）</div>
          <select
            className="form-group"
            style={{ width: 200, padding: '6px 10px' }}
            value={selectedBizKey || ''}
            onChange={(e) => setSelectedBizKey(e.target.value)}
          >
            <option value="">-- 选择业务Key --</option>
            {Array.isArray(businessKeys) && businessKeys.map(k => (
              k && k.business_key ? (
                <option key={k.business_key} value={k.business_key}>{k.business_key}</option>
              ) : null
            ))}
          </select>
        </div>
        <div style={{ width: '100%', height: 340 }}>
          {loading ? (
            <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
          ) : (
            <SVGLineChart
              data={chartData}
              bizKeys={selectedBizKey ? [selectedBizKey] : []}
              height={340}
            />
          )}
        </div>
      </div>

      <div className="chart-container">
        <div className="card-title">号段健康度表格</div>
        {!Array.isArray(segmentHealth) || segmentHealth.length === 0 ? (
          <div className="empty-state">
            <div className="empty-state-icon">📊</div>
            暂无号段模式业务Key
          </div>
        ) : (
          <table>
            <thead>
              <tr>
                <th>业务Key</th>
                <th>当前号段剩余百分比</th>
                <th>回收池大小</th>
                <th>日配额使用率</th>
                <th>最近1小时跳号次数</th>
              </tr>
            </thead>
            <tbody>
              {segmentHealth.map(h => {
                if (!h || !h.business_key) return null;
                const remainingWarn = (h.remaining_percentage || 0) < 20;
                const quotaWarn = (h.quota_usage || 0) >= 80;
                const skipWarn = (h.skip_count_1h || 0) > 0;
                return (
                  <tr key={h.business_key}>
                    <td style={{ fontWeight: 600 }}>{h.business_key}</td>
                    <td style={remainingWarn ? { color: '#dc2626', fontWeight: 600 } : {}}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <div style={{
                          width: 80, height: 8, background: '#e5e7eb',
                          borderRadius: 4, overflow: 'hidden'
                        }}>
                          <div style={{
                            width: `${Math.min(h.remaining_percentage || 0, 100)}%`,
                            height: '100%',
                            background: remainingWarn ? '#dc2626' : '#10b981'
                          }} />
                        </div>
                        {(h.remaining_percentage || 0).toFixed(1)}%
                      </div>
                    </td>
                    <td>
                      <span className="tag tag-blue">{h.recycle_pool_size || 0}</span>
                    </td>
                    <td style={quotaWarn ? { color: '#dc2626', fontWeight: 600 } : {}}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <div style={{
                          width: 80, height: 8, background: '#e5e7eb',
                          borderRadius: 4, overflow: 'hidden'
                        }}>
                          <div style={{
                            width: `${Math.min(h.quota_usage || 0, 100)}%`,
                            height: '100%',
                            background: quotaWarn ? ((h.quota_usage || 0) >= 95 ? '#dc2626' : '#f59e0b') : '#10b981'
                          }} />
                        </div>
                        {(h.quota_usage || 0).toFixed(1)}%
                      </div>
                    </td>
                    <td style={skipWarn ? { color: '#dc2626', fontWeight: 600 } : {}}>
                      <span className={`tag ${skipWarn ? 'tag-red' : 'tag-green'}`}>
                        {h.skip_count_1h || 0}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
