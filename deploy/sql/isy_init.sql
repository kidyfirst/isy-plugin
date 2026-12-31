-- =============================================================================
-- it's you~ (isy) Core Service Database Initialization Script
-- Target: SQLite (WAL mode recommended) / standard ANSI SQL (PG-friendly)
-- Deploy note: Run once on a fresh database before starting app/isy.
-- =============================================================================

CREATE TABLE IF NOT EXISTS users (
    user_id       VARCHAR(64) PRIMARY KEY,
    email         VARCHAR(254) NOT NULL DEFAULT '',
    is_guest      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_users_email ON users (email);

CREATE TABLE IF NOT EXISTS devices (
    device_id     VARCHAR(64) PRIMARY KEY,
    user_id       VARCHAR(64) NOT NULL,
    device_name   VARCHAR(128) NOT NULL DEFAULT '',
    os            VARCHAR(64) NOT NULL DEFAULT '',
    token_hash    VARCHAR(128) NOT NULL UNIQUE,
    last_seen_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_devices_user_id ON devices (user_id);

CREATE TABLE IF NOT EXISTS device_auth_codes (
    device_code   VARCHAR(128) PRIMARY KEY,
    user_code     VARCHAR(32) NOT NULL UNIQUE,
    device_id     VARCHAR(64) NOT NULL,
    suggested_email VARCHAR(254) NOT NULL DEFAULT '',
    approved_email VARCHAR(254) NOT NULL DEFAULT '',
    approved_user_id VARCHAR(64) NOT NULL DEFAULT '',
    status        VARCHAR(24) NOT NULL DEFAULT 'pending',
    expires_at    TIMESTAMP NOT NULL,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Open-ended Agent registry (no hardcoded 3+1 enum).
CREATE TABLE IF NOT EXISTS agent_registry (
    agent_id      VARCHAR(32) PRIMARY KEY,
    display_name  VARCHAR(64) NOT NULL,
    icon          VARCHAR(128) NOT NULL DEFAULT '',
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order    INT NOT NULL DEFAULT 100,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Canonical skill dictionary and alias normalization.
CREATE TABLE IF NOT EXISTS skill_dictionary (
    keyword       VARCHAR(64) PRIMARY KEY,
    category      VARCHAR(32) NOT NULL,
    aliases       TEXT NOT NULL DEFAULT '[]',
    base_weight   DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Daily skill report batch table (idempotent by user_id + device_id + report_date).
CREATE TABLE IF NOT EXISTS skill_reports (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       VARCHAR(64) NOT NULL,
    device_id     VARCHAR(64) NOT NULL,
    report_date   VARCHAR(10) NOT NULL,
    source_agents TEXT NOT NULL DEFAULT '[]',
    total_hits    INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, device_id, report_date)
);
CREATE INDEX IF NOT EXISTS idx_skill_reports_user_date ON skill_reports (user_id, report_date DESC);

-- Daily skill report item breakdown (tracks source_agent AND origin).
CREATE TABLE IF NOT EXISTS skill_report_items (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    report_id     BIGINT NOT NULL,
    user_id       VARCHAR(64) NOT NULL,
    report_date   VARCHAR(10) NOT NULL,
    keyword       VARCHAR(64) NOT NULL,
    category      VARCHAR(32) NOT NULL,
    source_agent  VARCHAR(32) NOT NULL,
    origin        VARCHAR(24) NOT NULL, -- user_prompt | tool_action | assistant_output
    hit_count     INT NOT NULL DEFAULT 0,
    weight        DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    UNIQUE (report_id, keyword, source_agent, origin)
);
CREATE INDEX IF NOT EXISTS idx_skill_report_items_user_date ON skill_report_items (user_id, report_date DESC);

-- Aggregated user capability profile table.
CREATE TABLE IF NOT EXISTS skill_profiles (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id           VARCHAR(64) NOT NULL,
    keyword           VARCHAR(64) NOT NULL,
    category          VARCHAR(32) NOT NULL,
    score_7d          DOUBLE PRECISION NOT NULL DEFAULT 0,
    score_30d         DOUBLE PRECISION NOT NULL DEFAULT 0,
    total_hits        INT NOT NULL DEFAULT 0,
    source_breakdown  TEXT NOT NULL DEFAULT '{}',
    origin_breakdown  TEXT NOT NULL DEFAULT '{}',
    trend             VARCHAR(16) NOT NULL DEFAULT 'flat',
    pinned            BOOLEAN NOT NULL DEFAULT FALSE,
    muted             BOOLEAN NOT NULL DEFAULT FALSE,
    first_seen_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, keyword)
);
CREATE INDEX IF NOT EXISTS idx_skill_profiles_user_score ON skill_profiles (user_id, muted, score_30d DESC);

-- Jobs catalog.
CREATE TABLE IF NOT EXISTS jobs (
    job_id        VARCHAR(64) PRIMARY KEY,
    source        VARCHAR(64) NOT NULL DEFAULT 'manual',
    external_id   VARCHAR(128) NOT NULL DEFAULT '',
    title         VARCHAR(200) NOT NULL,
    company       VARCHAR(128) NOT NULL,
    city          VARCHAR(64) NOT NULL DEFAULT '',
    remote        BOOLEAN NOT NULL DEFAULT FALSE,
    salary_min_k  INT NOT NULL DEFAULT 0,
    salary_max_k  INT NOT NULL DEFAULT 0,
    url           VARCHAR(512) NOT NULL DEFAULT '',
    description   TEXT NOT NULL DEFAULT '',
    tags          TEXT NOT NULL DEFAULT '[]',
    status        VARCHAR(24) NOT NULL DEFAULT 'published', -- draft | published | closed
    published_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_jobs_status_pub ON jobs (status, published_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_source_ext ON jobs (source, external_id);

-- User-job matching & feedback table.
CREATE TABLE IF NOT EXISTS job_matches (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id           VARCHAR(64) NOT NULL,
    job_id            VARCHAR(64) NOT NULL,
    score             DOUBLE PRECISION NOT NULL DEFAULT 0,
    matched_keywords  TEXT NOT NULL DEFAULT '[]',
    missing_keywords  TEXT NOT NULL DEFAULT '[]',
    feedback_action   VARCHAR(32) NOT NULL DEFAULT '', -- applied | dismissed | saved | blocked_company
    feedback_reason   VARCHAR(256) NOT NULL DEFAULT '',
    matched_at        TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, job_id)
);
CREATE INDEX IF NOT EXISTS idx_job_matches_user_score ON job_matches (user_id, score DESC);

-- User job & notification preferences.
CREATE TABLE IF NOT EXISTS preferences (
    user_id       VARCHAR(64) PRIMARY KEY,
    cities        TEXT NOT NULL DEFAULT '[]',
    min_salary_k  INT NOT NULL DEFAULT 0,
    remote_only   BOOLEAN NOT NULL DEFAULT FALSE,
    daily_limit   INT NOT NULL DEFAULT 3,
    quiet_hours   VARCHAR(32) NOT NULL DEFAULT '',
    channels      TEXT NOT NULL DEFAULT '[{"channel_type":"in_app","target":"","enabled":true,"min_score":0}]',
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Logical notification record.
CREATE TABLE IF NOT EXISTS notifications (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       VARCHAR(64) NOT NULL,
    job_id        VARCHAR(64) NOT NULL,
    title         VARCHAR(256) NOT NULL,
    summary       TEXT NOT NULL DEFAULT '',
    score         DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_created ON notifications (user_id, created_at DESC);

-- Per-channel delivery & reach status tracking.
CREATE TABLE IF NOT EXISTS notification_deliveries (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    notification_id  BIGINT NOT NULL,
    user_id          VARCHAR(64) NOT NULL,
    channel_type     VARCHAR(32) NOT NULL, -- in_app | feishu | wecom | dingtalk | email | ...
    target           VARCHAR(255) NOT NULL DEFAULT '',
    status           VARCHAR(24) NOT NULL DEFAULT 'pending', -- pending | delivered | failed | skipped
    is_reached       BOOLEAN NOT NULL DEFAULT FALSE,
    attempt_count    INT NOT NULL DEFAULT 0,
    external_msg_id  VARCHAR(128) NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    reached_at       TIMESTAMP NULL,
    next_retry_at    TIMESTAMP NULL,
    updated_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (notification_id, channel_type)
);
CREATE INDEX IF NOT EXISTS idx_deliveries_user_channel ON notification_deliveries (user_id, channel_type, is_reached);

-- One-time tracking tickets bound to (notification_id, user_id, job_id) for open-rate stats.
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

-- Push batch history and per-batch ticket mapping for push effect stats.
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

-- =============================================================================
-- Seed Data (Idempotent)
-- =============================================================================

INSERT OR IGNORE INTO agent_registry (agent_id, display_name, icon, enabled, sort_order) VALUES
    ('claude',      'Claude Code',      'terminal', TRUE, 10),
    ('codex',       'OpenAI Codex CLI', 'cpu',      TRUE, 20),
    ('antigravity', 'Antigravity',      'orbit',    TRUE, 30),
    ('workbuddy',   'WorkBuddy',        'sparkles', TRUE, 40);

INSERT OR IGNORE INTO skill_dictionary (keyword, category, aliases, base_weight, enabled) VALUES
    ('go',          'lang',      '["golang","go语言"]',                    1.2, TRUE),
    ('typescript',  'lang',      '["ts"]',                                 1.1, TRUE),
    ('python',      'lang',      '["py"]',                                 1.1, TRUE),
    ('rust',        'lang',      '["rs"]',                                 1.2, TRUE),
    ('kratos',      'framework', '["go-kratos"]',                          1.4, TRUE),
    ('react',       'framework', '["reactjs","react19"]',                  1.2, TRUE),
    ('nextjs',      'framework', '["next.js","next"]',                     1.2, TRUE),
    ('grpc',        'framework', '["protobuf","proto3"]',                  1.3, TRUE),
    ('kubernetes',  'infra',     '["k8s","kube"]',                         1.4, TRUE),
    ('docker',      'infra',     '["dockerfile","container"]',             1.0, TRUE),
    ('postgresql',  'db',        '["postgres","pg"]',                      1.2, TRUE),
    ('redis',       'db',        '[]',                                     1.1, TRUE),
    ('sqlite',      'db',        '[]',                                     1.0, TRUE),
    ('llm-rag',     'ai',        '["rag","vector-db"]',                    1.4, TRUE),
    ('agent',       'ai',        '["mcp","ai-agent"]',                     1.3, TRUE),
    ('git',         'tool',      '[]',                                     0.4, TRUE),
    ('bash',        'tool',      '["shell","zsh"]',                        0.4, TRUE),
    ('json',        'tool',      '[]',                                     0.3, TRUE),
    ('markdown',    'tool',      '["md"]',                                 0.3, TRUE);
