import React, { useState, useEffect } from 'react';
import { api } from '../api.js';

const STRATEGY_LABEL = {
  snowflake: { label: 'Snowflake', cls: 'tag-blue' },
  segment: { label: '号段模式', cls: 'tag-orange' },
};

export default function BusinessKeys() {
  const [keys, setKeys] = useState([]);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [showEdit, setShowEdit] = useState(null);
  const [showTokens, setShowTokens] = useState(null);
  const [tokens, setTokens] = useState([]);
  const [bufferStatus, setBufferStatus] = useState({});
  const [newTokenForm, setNewTokenForm] = useState({ token_name: '', days: 0 });
  const [form, setForm] = useState({
    business_key: '',
    strategy_type: 'snowflake',
    segment_step: 1000,
    daily_estimate: 0,
    daily_quota: 0,
    rps_limit: 0,
    description: '',
  });

  const loadKeys = async () => {
    setLoading(true);
    try {
      const data = await api.listBusinessKeys();
      setKeys(data);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { loadKeys(); }, []);

  const loadBufferStatus = async (key) => {
    try {
      const data = await api.getBufferStatus(key);
      setBufferStatus(prev => ({ ...prev, [key]: data }));
    } catch (e) {}
  };

  const handleCreate = async () => {
    try {
      if (!form.business_key) {
        alert('请输入业务Key');
        return;
      }
      await api.createBusinessKey(form);
      setShowCreate(false);
      setForm({ business_key: '', strategy_type: 'snowflake', segment_step: 1000, daily_estimate: 0, daily_quota: 0, rps_limit: 0, description: '' });
      loadKeys();
    } catch (e) {
        alert('创建失败: ' + e.message);
      }
  };

  const handleUpdate = async () => {
    try {
      const params = {};
      if (showEdit.strategy_type !== undefined) params.strategy_type = showEdit.strategy_type;
      if (showEdit.segment_step !== undefined) params.segment_step = Number(showEdit.segment_step);
      if (showEdit.daily_estimate !== undefined) params.daily_estimate = Number(showEdit.daily_estimate);
      if (showEdit.daily_quota !== undefined) params.daily_quota = Number(showEdit.daily_quota);
      if (showEdit.rps_limit !== undefined) params.rps_limit = Number(showEdit.rps_limit);
      if (showEdit.description !== undefined) params.description = showEdit.description;
      await api.updateBusinessKey(showEdit.business_key, params);
      setShowEdit(null);
      loadKeys();
    } catch (e) {
      alert('更新失败: ' + e.message);
    }
  };

  const handleDisable = async (k, enable) => {
    try {
      if (enable) {
        await api.enableBusinessKey(k);
      } else {
        await api.disableBusinessKey(k);
      }
      loadKeys();
    } catch (e) {
      alert('操作失败: ' + e.message);
    }
  };

  const loadTokens = async (k) => {
    try {
      const data = await api.listTokens(k);
      setTokens(data);
    } catch (e) {}
  };

  const handleCreateToken = async () => {
    try {
      if (!newTokenForm.token_name) {
        alert('请输入Token名称');
        return;
      }
      await api.createToken(showTokens, newTokenForm);
      setNewTokenForm({ token_name: '', days: 0 });
      loadTokens(showTokens);
    } catch (e) {
      alert('创建Token失败: ' + e.message);
    }
  };

  const handleRevokeToken = async (token) => {
    if (!confirm('确认吊销此Token？')) return;
    try {
      await api.revokeToken(token);
      loadTokens(showTokens);
    } catch (e) {
      alert('吊销失败: ' + e.message);
    }
  };

  return (
    <div>
      <div className="page-title">
        <span>🔑 业务Key管理</span>
        <button className="btn btn-primary" onClick={() => setShowCreate(true)}>+ 新增业务Key</button>
      </div>

      <div className="card">
        {loading ? (
          <div className="empty-state"><div className="empty-state-icon">⏳</div>加载中...</div>
        ) : keys.length === 0 ? (
          <div className="empty-state"><div className="empty-state-icon">🔑</div>暂无业务Key</div>
        ) : (
          <table>
            <thead>
              <tr>
              <th>业务Key</th>
              <th>策略</th>
              <th>步长</th>
              <th>当前最大ID</th>
              <th>日均预估</th>
              <th>日配额</th>
              <th>RPS限制</th>
              <th>描述</th>
              <th>状态</th>
              <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {keys.map(k => (
                <tr key={k.id}>
                  <td style={{ fontWeight: 600, color: '#111827' }}>{k.business_key}</td>
                  <td><span className={`tag ${STRATEGY_LABEL[k.strategy_type]?.cls || 'tag-gray'}`}>
                    {STRATEGY_LABEL[k.strategy_type]?.label || k.strategy_type}
                  </span></td>
                  <td>{k.segment_step}</td>
                  <td style={{ fontFamily: 'monospace' }}>{k.max_id.toLocaleString()}</td>
                  <td>{k.daily_estimate.toLocaleString()}</td>
                  <td>{k.daily_quota > 0 ? k.daily_quota.toLocaleString() : '不限'}</td>
                  <td>{k.rps_limit > 0 ? k.rps_limit : '不限'}</td>
                  <td style={{ maxWidth: 200 }}>{k.description || '-'}</td>
                  <td>
                    {k.enabled
                      ? <span className="tag tag-green">正常</span>
                      : <span className="tag tag-red">已禁用</span>}
                  </td>
                  <td>
                    <div className="action-buttons">
                      <button
                      className="btn btn-sm btn-secondary"
                      onClick={() => {
                        loadBufferStatus(k.business_key);
                        setShowEdit({ ...k });
                      }}
                    >编辑</button>
                    {k.enabled ? (
                      <button className="btn btn-sm btn-danger" onClick={() => handleDisable(k.business_key, false)}>禁用</button>
                    ) : (
                      <button className="btn btn-sm btn-success" onClick={() => handleDisable(k.business_key, true)}>启用</button>
                    )}
                    <button className="btn btn-sm btn-secondary" onClick={() => { setShowTokens(k.business_key); loadTokens(k.business_key); }}>Token</button>
                  </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {showCreate && (
        <div className="modal-mask" onClick={() => setShowCreate(false)}>
          <div className="modal" onClick={e => e.stopPropagation()}>
            <div className="modal-header">
              <h3>新增业务Key</h3>
              <button className="modal-close" onClick={() => setShowCreate(false)}>✕</button>
            </div>
            <div className="modal-body">
              <div className="form-row">
                <div className="form-group">
                  <label>业务Key *</label>
                  <input
                    type="text"
                    value={form.business_key}
                    onChange={e => setForm({ ...form, business_key: e.target.value })}
                    placeholder="如: order_service"
                  />
                </div>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>生成策略</label>
                  <select
                    value={form.strategy_type}
                    onChange={e => setForm({ ...form, strategy_type: e.target.value })}
                  >
                    <option value="snowflake">Snowflake</option>
                    <option value="segment">号段模式</option>
                  </select>
                </div>
                <div className="form-group">
                  <label>号段步长</label>
                  <input
                    type="number"
                    value={form.segment_step}
                    onChange={e => setForm({ ...form, segment_step: Number(e.target.value) })}
                    min="1"
                  />
                </div>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>日均预估量</label>
                  <input
                    type="number"
                    value={form.daily_estimate}
                    onChange={e => setForm({ ...form, daily_estimate: Number(e.target.value) })}
                    min="0"
                  />
                </div>
                <div className="form-group">
                  <label>日配额上限(0=不限)</label>
                  <input
                    type="number"
                    value={form.daily_quota}
                    onChange={e => setForm({ ...form, daily_quota: Number(e.target.value) })}
                    min="0"
                  />
                </div>
                <div className="form-group">
                  <label>RPS限制(0=不限)</label>
                  <input
                    type="number"
                    value={form.rps_limit}
                    onChange={e => setForm({ ...form, rps_limit: Number(e.target.value) })}
                    min="0"
                  />
                </div>
              </div>
              <div className="form-group">
                <label>描述</label>
                <textarea
                  rows={3}
                  value={form.description}
                  onChange={e => setForm({ ...form, description: e.target.value })}
                />
              </div>
            </div>
            <div className="modal-footer">
              <button className="btn btn-secondary" onClick={() => setShowCreate(false)}>取消</button>
              <button className="btn btn-primary" onClick={handleCreate}>创建</button>
            </div>
          </div>
        </div>
        )}

      {showEdit && (
        <div className="modal-mask" onClick={() => setShowEdit(null)}>
          <div className="modal" onClick={e => e.stopPropagation()}>
            <div className="modal-header">
              <h3>编辑业务Key: {showEdit.business_key}</h3>
              <button className="modal-close" onClick={() => setShowEdit(null)}>✕</button>
            </div>
            <div className="modal-body">
              <div className="form-row">
                <div className="form-group">
                  <label>生成策略</label>
                  <select
                    value={showEdit.strategy_type}
                    onChange={e => setShowEdit({ ...showEdit, strategy_type: e.target.value })}
                  >
                    <option value="snowflake">Snowflake</option>
                    <option value="segment">号段模式</option>
                  </select>
                </div>
                <div className="form-group">
                  <label>号段步长</label>
                  <input
                    type="number"
                    value={showEdit.segment_step}
                    onChange={e => setShowEdit({ ...showEdit, segment_step: Number(e.target.value) })}
                    min="1"
                  />
                </div>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>日均预估量</label>
                  <input
                    type="number"
                    value={showEdit.daily_estimate}
                    onChange={e => setShowEdit({ ...showEdit, daily_estimate: Number(e.target.value) })}
                    min="0"
                  />
                </div>
                <div className="form-group">
                  <label>日配额上限(0=不限)</label>
                  <input
                    type="number"
                    value={showEdit.daily_quota}
                    onChange={e => setShowEdit({ ...showEdit, daily_quota: Number(e.target.value) })}
                    min="0"
                  />
                </div>
                <div className="form-group">
                  <label>RPS限制(0=不限)</label>
                  <input
                    type="number"
                    value={showEdit.rps_limit}
                    onChange={e => setShowEdit({ ...showEdit, rps_limit: Number(e.target.value) })}
                    min="0"
                  />
                </div>
              </div>
              <div className="form-group">
                <label>描述</label>
                <textarea
                  rows={3}
                  value={showEdit.description || ''}
                  onChange={e => setShowEdit({ ...showEdit, description: e.target.value })}
                />
              </div>
              {bufferStatus[showEdit.business_key] && showEdit.strategy_type === 'segment' && (
                <div style={{ marginTop: 12 }}>
                  <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>号段Buffer状态</div>
                  <div className="json-preview">{JSON.stringify(bufferStatus[showEdit.business_key], null, 2)}</div>
                </div>
              )}
            </div>
            <div className="modal-footer">
              <button className="btn btn-secondary" onClick={() => setShowEdit(null)}>取消</button>
              <button className="btn btn-primary" onClick={handleUpdate}>保存</button>
            </div>
          </div>
        </div>
      )}

      {showTokens && (
        <div className="modal-mask" onClick={() => setShowTokens(null)}>
          <div className="modal" style={{ width: 720 }} onClick={e => e.stopPropagation()}>
            <div className="modal-header">
              <h3>API Token管理 - {showTokens}</h3>
              <button className="modal-close" onClick={() => setShowTokens(null)}>✕</button>
            </div>
            <div className="modal-body">
              <div style={{ background: '#f9fafb', padding: 14, borderRadius: 6, marginBottom: 14 }}>
                <div className="form-row" style={{ marginBottom: 0 }}>
                  <div className="form-group" style={{ minWidth: 160 }}>
                    <label>Token名称</label>
                    <input
                      type="text"
                      value={newTokenForm.token_name}
                      onChange={e => setNewTokenForm({ ...newTokenForm, token_name: e.target.value })}
                      placeholder="如: 生产环境"
                    />
                  </div>
                  <div className="form-group" style={{ minWidth: 140 }}>
                    <label>有效期(天,0=永久)</label>
                    <input
                      type="number"
                      value={newTokenForm.days}
                      onChange={e => setNewTokenForm({ ...newTokenForm, days: Number(e.target.value) })}
                      min="0"
                    />
                  </div>
                  <div className="form-group" style={{ minWidth: 100, alignSelf: 'flex-end' }}>
                    <button className="btn btn-primary" onClick={handleCreateToken}>生成Token</button>
                  </div>
                </div>
              </div>
              {tokens.length === 0 ? (
                <div className="empty-state" style={{ padding: 24 }}>
                  <div className="empty-state-icon" style={{ fontSize: 32 }}>🔐</div>暂无Token
                </div>
              ) : (
                <div style={{ maxHeight: 320, overflow: 'auto' }}>
                  <table>
                    <thead>
                    <tr>
                      <th>名称</th>
                      <th>Token</th>
                      <th>状态</th>
                      <th>过期时间</th>
                      <th>创建时间</th>
                      <th>操作</th>
                    </tr>
                    </thead>
                    <tbody>
                    {tokens.map(t => (
                      <tr key={t.id}>
                        <td>{t.token_name}</td>
                        <td style={{ fontFamily: 'monospace', fontSize: 11, maxWidth: 180, overflow: 'hidden', textOverflow: 'ellipsis' }}>
                          {t.token.slice(0, 12)}...
                        </td>
                        <td>
                          {t.revoked
                            ? <span className="tag tag-red">已吊销</span>
                            : t.expires_at && new Date(t.expires_at) < new Date()
                            ? <span className="tag tag-gray">已过期</span>
                            : <span className="tag tag-green">有效</span>}
                        </td>
                        <td style={{ fontSize: 12 }}>{t.expires_at ? new Date(t.expires_at).toLocaleString('zh-CN') : '永久'}</td>
                        <td style={{ fontSize: 12 }}>{new Date(t.created_at).toLocaleString('zh-CN')}</td>
                        <td>
                          {!t.revoked && (
                            <button
                              className="btn btn-sm btn-danger"
                              onClick={() => handleRevokeToken(t.token)}
                            >吊销</button>
                          )}
                        </td>
                      </tr>
                    ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
            <div className="modal-footer">
              <button className="btn btn-secondary" onClick={() => setShowTokens(null)}>关闭</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
