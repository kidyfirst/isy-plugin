-- Migration 0002: Persistent admin sessions surviving service restarts
-- Forward-only, additive, idempotent. Safe on existing production databases.

CREATE TABLE IF NOT EXISTS admin_sessions (
    token_hash   VARCHAR(128) PRIMARY KEY,
    admin_id     VARCHAR(64) NOT NULL,
    expires_at   TIMESTAMP NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_admin ON admin_sessions (admin_id);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions (expires_at);
