-- =============================================================================
-- it's you~ (isy) Admin Microservice Database Initialization Script
-- Target: SQLite (WAL mode recommended) / standard ANSI SQL (PG-friendly)
-- Deploy note: Run once on a fresh admin database before starting app/admin.
-- =============================================================================

CREATE TABLE IF NOT EXISTS roles (
    role_code    VARCHAR(32) PRIMARY KEY,
    display_name VARCHAR(64) NOT NULL,
    description  VARCHAR(256) NOT NULL DEFAULT '',
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS role_permissions (
    role_code    VARCHAR(32) NOT NULL,
    permission   VARCHAR(64) NOT NULL,
    PRIMARY KEY (role_code, permission)
);

CREATE TABLE IF NOT EXISTS admin_users (
    admin_id       VARCHAR(64) PRIMARY KEY,
    username       VARCHAR(64) NOT NULL UNIQUE,
    display_name   VARCHAR(64) NOT NULL,
    password_hash  VARCHAR(256) NOT NULL,
    role_code      VARCHAR(32) NOT NULL,
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS admin_sessions (
    token_hash   VARCHAR(128) PRIMARY KEY,
    admin_id     VARCHAR(64) NOT NULL,
    expires_at   TIMESTAMP NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_admin ON admin_sessions (admin_id);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions (expires_at);

CREATE TABLE IF NOT EXISTS audit_logs (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    admin_id     VARCHAR(64) NOT NULL,
    username     VARCHAR(64) NOT NULL,
    action       VARCHAR(64) NOT NULL,
    target_id    VARCHAR(128) NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    ip           VARCHAR(64) NOT NULL DEFAULT '',
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_admin_created ON audit_logs (admin_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action_created ON audit_logs (action, created_at DESC);

-- =============================================================================
-- Seed RBAC Roles & Permissions (Idempotent)
-- NOTE: Do NOT hardcode production admin passwords here. Bootstrap the first
-- super_admin via environment variables ATREUS_BOOTSTRAP_ADMIN_USER / PASSWORD.
-- =============================================================================

INSERT OR IGNORE INTO roles (role_code, display_name, description) VALUES
    ('super_admin', '超级管理员', '拥有全部权限，包括账号角色与审计日志'),
    ('operator',    '运营/招聘',  '管理职位信息与 Agent 注册表'),
    ('analyst',     '画像分析师', '只读查询用户脱敏技能关键词与画像');

INSERT OR IGNORE INTO role_permissions (role_code, permission) VALUES
    ('super_admin', '*'),
    ('operator',    'job:read'),
    ('operator',    'job:write'),
    ('operator',    'job:delete'),
    ('operator',    'agent:read'),
    ('operator',    'agent:write'),
    ('analyst',     'user:read'),
    ('analyst',     'profile:read');
