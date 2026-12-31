-- Migration 0002: One-time tracking tickets bound to (notification_id, user_id, job_id)
-- Forward-only, additive, idempotent. Safe on existing production databases.

CREATE TABLE IF NOT EXISTS notification_open_tickets (
    ticket          VARCHAR(96) PRIMARY KEY,
    notification_id BIGINT NOT NULL UNIQUE,
    user_id         VARCHAR(64) NOT NULL,
    job_id          VARCHAR(64) NOT NULL,
    opened_at       TIMESTAMP NULL,
    created_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_open_tickets_job ON notification_open_tickets (job_id);
CREATE INDEX IF NOT EXISTS idx_open_tickets_user ON notification_open_tickets (user_id);
