-- Migration 0003: Push batch history and per-batch ticket mapping for effect stats.
-- Forward-only, additive, idempotent. Safe on existing production databases.

CREATE TABLE IF NOT EXISTS push_batches (
    batch_id         VARCHAR(64) PRIMARY KEY,
    job_id           VARCHAR(64) NOT NULL,
    mode             VARCHAR(16) NOT NULL, -- auto | manual
    operator_name    VARCHAR(64) NOT NULL DEFAULT '',
    status           VARCHAR(24) NOT NULL DEFAULT 'running', -- matching | pushing | completed | failed
    target_users     INT NOT NULL DEFAULT 0,
    success_users    INT NOT NULL DEFAULT 0,
    delivery_count   INT NOT NULL DEFAULT 0,
    reached_count    INT NOT NULL DEFAULT 0,
    channels         TEXT NOT NULL DEFAULT '[]',
    filter_summary   TEXT NOT NULL DEFAULT '',
    started_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at      TIMESTAMP NULL
);
CREATE INDEX IF NOT EXISTS idx_push_batches_job_started ON push_batches (job_id, started_at DESC);

CREATE TABLE IF NOT EXISTS push_batch_tickets (
    batch_id         VARCHAR(64) NOT NULL,
    ticket           VARCHAR(96) NOT NULL,
    PRIMARY KEY (batch_id, ticket)
);
CREATE INDEX IF NOT EXISTS idx_push_batch_tickets_ticket ON push_batch_tickets (ticket);
