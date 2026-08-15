import React, { useState, useEffect, useRef, Component } from 'react';
import { Routes, Route, Navigate, useNavigate, useLocation } from 'react-router-dom';
import Dashboard from './pages/Dashboard.jsx';
import BusinessKeys from './pages/BusinessKeys.jsx';
import Nodes from './pages/Nodes.jsx';
import RecyclePool from './pages/RecyclePool.jsx';
import AuditLogs from './pages/AuditLogs.jsx';
import AnalysisCenter from './pages/AnalysisCenter.jsx';
import { api, getToken, setToken } from './api.js';

const MENU = [
  { key: 'dashboard', label: '监控Dashboard', icon: '📊' },
  { key: 'analysis', label: '分析中心', icon: '🔍' },
  { key: 'business', label: '业务Key管理', icon: '🔑' },
  { key: 'recycle', label: '回收池管理', icon: '♻️' },
  { key: 'nodes', label: '节点状态', icon: '🖥️' },
  { key: 'audit', label: '操作审计', icon: '📋' },
];

class ErrorBoundary extends Component {
  constructor(props) {
    super(props);
    this.state = { hasError: false, error: null, pathname: props.pathname };
  }

  static getDerivedStateFromError(error) {
    return { hasError: true, error };
  }

  static getDerivedStateFromProps(props, state) {
    if (props.pathname !== state.pathname) {
      return { hasError: false, error: null, pathname: props.pathname };
    }
    return null;
  }

  componentDidCatch(error, errorInfo) {
    console.error('ErrorBoundary caught an error:', error, errorInfo);
  }

  render() {
    if (this.state.hasError) {
      return (
        <div style={{ padding: 40, textAlign: 'center' }}>
          <h2 style={{ color: '#dc2626', marginBottom: 16 }}>页面出错了</h2>
          <p style={{ color: '#6b7280', marginBottom: 12 }}>
            {this.state.error?.message || '发生了未知错误'}
          </p>
          <button
            className="btn btn-primary"
            onClick={() => {
              this.setState({ hasError: false, error: null });
            }}
          >
            重试
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}

function AlertBell({ onNewAlert }) {
  const [unackCount, setUnackCount] = useState(0);
  const [showPanel, setShowPanel] = useState(false);
  const [recentAlerts, setRecentAlerts] = useState([]);
  const eventSourceRef = useRef(null);
  const panelRef = useRef(null);
  const hasInitRef = useRef(false);

  const loadUnack = async () => {
    try {
      const alerts = await api.listUnacknowledgedAlerts();
      setUnackCount(alerts?.length || 0);
      setRecentAlerts(alerts?.slice(0, 20) || []);
    } catch (e) {
      console.error(e);
    }
  };

  useEffect(() => {
    loadUnack();
    const timer = setInterval(loadUnack, 30000);

    const token = getToken();
    const protocol = window.location.protocol === 'https:' ? 'https:' : 'http:';
    const baseUrl = `${protocol}//${window.location.host}`;
    const es = new EventSource(`${baseUrl}/api/v1/admin/analysis/alerts/stream?token=${encodeURIComponent(token)}`, {
      withCredentials: false,
    });

    es.addEventListener('init', (event) => {
      try {
        const data = JSON.parse(event.data);
        if (data.unacknowledged_count !== undefined) {
          setUnackCount(data.unacknowledged_count);
        }
        if (Array.isArray(data.recent_alerts)) {
          setRecentAlerts(data.recent_alerts.slice(0, 20));
        }
        hasInitRef.current = true;
      } catch (e) {
        console.error('Failed to parse init event:', e);
      }
    });

    es.addEventListener('alert', (event) => {
      try {
        const alert = JSON.parse(event.data);
        setUnackCount(prev => prev + 1);
        setRecentAlerts(prev => [alert, ...prev].slice(0, 20));
        if (onNewAlert) onNewAlert(alert);
      } catch (e) {
        console.error(e);
      }
    });

    es.onerror = () => {
    };

    eventSourceRef.current = es;

    return () => {
      clearInterval(timer);
      if (es) es.close();
    };
  }, [onNewAlert]);

  useEffect(() => {
    const handleClickOutside = (e) => {
      if (panelRef.current && !panelRef.current.contains(e.target)) {
        setShowPanel(false);
      }
    };
    if (showPanel) {
      document.addEventListener('mousedown', handleClickOutside);
      return () => document.removeEventListener('mousedown', handleClickOutside);
    }
  }, [showPanel]);

  const handleAcknowledge = async (id) => {
    try {
      await api.acknowledgeAlert(id);
      setRecentAlerts(prev => prev.filter(a => a.id !== id));
      setUnackCount(prev => Math.max(0, prev - 1));
    } catch (e) {
      console.error(e);
    }
  };

  return (
    <div className="alert-bell-container" ref={panelRef}>
      <div className="alert-bell" onClick={() => setShowPanel(!showPanel)}>
        <span style={{ fontSize: 22 }}>🔔</span>
        {unackCount > 0 && (
          <span className="alert-bell-badge">{unackCount > 99 ? '99+' : unackCount}</span>
        )}
      </div>
      {showPanel && (
        <div className="alert-panel">
          <div className="alert-panel-header">
            <span style={{ fontWeight: 600 }}>最近告警</span>
            <span style={{ fontSize: 12, color: '#6b7280' }}>{unackCount} 条未确认</span>
          </div>
          <div className="alert-panel-body">
            {recentAlerts.length === 0 ? (
              <div className="empty-state" style={{ padding: 24 }}>
                <div className="empty-state-icon" style={{ fontSize: 32 }}>✅</div>
                暂无告警
              </div>
            ) : (
              recentAlerts.map(a => (
                <div
                  key={a.id}
                  className={`alert-panel-item ${a.severity === 'critical' ? 'critical' : 'warning'}`}
                >
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 2 }}>
                      <span className={`tag ${a.severity === 'critical' ? 'tag-red' : 'tag-orange'}`}>
                        {a.severity}
                      </span>
                      <span style={{ fontWeight: 600, fontSize: 13 }}>{a.business_key}</span>
                    </div>
                    <div style={{ fontSize: 12, color: '#4b5563', marginBottom: 4 }}>{a.message}</div>
                    <div style={{ fontSize: 11, color: '#9ca3af' }}>
                      {new Date(a.created_at).toLocaleString('zh-CN')}
                    </div>
                  </div>
                  {!a.acknowledged && (
                    <button
                      className="btn btn-sm btn-success"
                      style={{ marginLeft: 8 }}
                      onClick={() => handleAcknowledge(a.id)}
                    >
                      ✓
                    </button>
                  )}
                </div>
              ))
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export default function App() {
  const navigate = useNavigate();
  const location = useLocation();
  const [token, setTokenState] = useState(getToken());

  useEffect(() => {
    setToken(token);
  }, [token]);

  const currentKey = MENU.find(m => location.pathname.includes(m.key))?.key || 'dashboard';

  const goTo = (key) => {
    switch (key) {
      case 'dashboard': navigate('/dashboard'); break;
      case 'analysis': navigate('/analysis'); break;
      case 'business': navigate('/business'); break;
      case 'recycle': navigate('/recycle'); break;
      case 'nodes': navigate('/nodes'); break;
      case 'audit': navigate('/audit'); break;
    }
  };

  return (
    <ErrorBoundary pathname={location.pathname}>
      <div className="app">
        <header className="app-header">
          <h1>
            <span className="logo-icon">ID</span>
            全局唯一ID生成服务 管理后台
          </h1>
          <div style={{ display: 'flex', alignItems: 'center', gap: 20 }}>
            <AlertBell />
            <div className="token-input">
              <span style={{ fontSize: 13, opacity: 0.9 }}>Admin Token:</span>
              <input
                type="text"
                value={token}
                onChange={(e) => setTokenState(e.target.value)}
                placeholder="请输入管理员Token"
              />
            </div>
          </div>
        </header>
        <div className="app-body">
          <aside className="app-sidebar">
            {MENU.map(item => (
              <div
                key={item.key}
                className={`sidebar-item ${currentKey === item.key ? 'active' : ''}`}
                onClick={() => goTo(item.key)}
              >
                <span className="sidebar-icon">{item.icon}</span>
                <span>{item.label}</span>
              </div>
            ))}
          </aside>
          <main className="app-content">
            <Routes>
              <Route path="/" element={<Navigate to="/dashboard" replace />} />
              <Route path="/dashboard" element={<Dashboard />} />
              <Route path="/analysis" element={<AnalysisCenter />} />
              <Route path="/business" element={<BusinessKeys />} />
              <Route path="/recycle" element={<RecyclePool />} />
              <Route path="/nodes" element={<Nodes />} />
              <Route path="/audit" element={<AuditLogs />} />
            </Routes>
          </main>
        </div>
      </div>
    </ErrorBoundary>
  );
}
