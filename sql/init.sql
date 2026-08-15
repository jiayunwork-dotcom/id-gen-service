-- 业务Key表
CREATE TABLE IF NOT EXISTS business_keys (
    id BIGSERIAL PRIMARY KEY,
    business_key VARCHAR(128) NOT NULL UNIQUE,
    strategy_type VARCHAR(32) NOT NULL DEFAULT 'snowflake',
    segment_step BIGINT NOT NULL DEFAULT 1000,
    max_id BIGINT NOT NULL DEFAULT 0,
    daily_estimate BIGINT NOT NULL DEFAULT 0,
    daily_quota BIGINT NOT NULL DEFAULT 0,
    rps_limit BIGINT NOT NULL DEFAULT 0,
    description TEXT DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_business_keys_key ON business_keys(business_key);

-- WorkerID注册表（Snowflake）
CREATE TABLE IF NOT EXISTS worker_nodes (
    worker_id INTEGER PRIMARY KEY CHECK (worker_id >= 0 AND worker_id <= 1023),
    node_ip VARCHAR(64) NOT NULL,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status VARCHAR(32) NOT NULL DEFAULT 'online'
);

CREATE INDEX IF NOT EXISTS idx_worker_nodes_heartbeat ON worker_nodes(heartbeat_at);
CREATE INDEX IF NOT EXISTS idx_worker_nodes_ip ON worker_nodes(node_ip);

-- API Token表
CREATE TABLE IF NOT EXISTS api_tokens (
    id BIGSERIAL PRIMARY KEY,
    business_key VARCHAR(128) NOT NULL REFERENCES business_keys(business_key) ON DELETE CASCADE,
    token VARCHAR(256) NOT NULL UNIQUE,
    token_name VARCHAR(128) NOT NULL,
    expires_at TIMESTAMPTZ,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_by VARCHAR(128) NOT NULL DEFAULT 'system',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_business_key ON api_tokens(business_key);
CREATE INDEX IF NOT EXISTS idx_api_tokens_token ON api_tokens(token);

-- 审计日志表
CREATE TABLE IF NOT EXISTS audit_logs (
    id BIGSERIAL PRIMARY KEY,
    operator VARCHAR(128) NOT NULL,
    action VARCHAR(64) NOT NULL,
    target_type VARCHAR(64) NOT NULL,
    target_key VARCHAR(256) NOT NULL,
    old_value JSONB,
    new_value JSONB,
    change_summary TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at);
CREATE INDEX IF NOT EXISTS idx_audit_logs_target ON audit_logs(target_type, target_key);

-- 初始化管理员Token（用于管理后台，默认不过期）
-- Token: admin-token-0000000000000001
INSERT INTO business_keys (business_key, strategy_type, segment_step, daily_estimate, description, enabled)
VALUES ('_admin_internal', 'snowflake', 1000, 0, '内部管理专用Key', TRUE)
ON CONFLICT (business_key) DO NOTHING;

INSERT INTO api_tokens (business_key, token, token_name, created_by, created_at)
VALUES ('_admin_internal', 'admin-token-0000000000000001', '管理员默认Token', 'system', NOW())
ON CONFLICT (token) DO NOTHING;

CREATE TABLE IF NOT EXISTS alert_events (
    id BIGSERIAL PRIMARY KEY,
    business_key VARCHAR(128) NOT NULL,
    alert_type VARCHAR(64) NOT NULL,
    severity VARCHAR(16) NOT NULL CHECK (severity IN ('warning', 'critical')),
    message TEXT NOT NULL,
    context_json JSONB DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged BOOLEAN NOT NULL DEFAULT FALSE,
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by VARCHAR(128)
);

CREATE INDEX IF NOT EXISTS idx_alert_events_created_at ON alert_events(created_at);
CREATE INDEX IF NOT EXISTS idx_alert_events_business_key ON alert_events(business_key);
CREATE INDEX IF NOT EXISTS idx_alert_events_acknowledged ON alert_events(acknowledged);
CREATE INDEX IF NOT EXISTS idx_alert_events_severity ON alert_events(severity);
