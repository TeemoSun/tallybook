-- 0001_init: 全量初始 schema（对应 docs/implementation-plan.md §4）
-- 流水
CREATE TABLE transactions (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  seq           INTEGER NOT NULL UNIQUE,        -- 用户可见编号 #128
  ledger_id     INTEGER NOT NULL DEFAULT 1,
  direction     TEXT NOT NULL CHECK (direction IN ('income','expense')),
  amount_cents  INTEGER NOT NULL CHECK (amount_cents > 0 AND amount_cents <= 9999999),
  currency      TEXT NOT NULL DEFAULT 'CNY',
  category_id   INTEGER REFERENCES categories(id),   -- NULL = 待分类
  payment_method TEXT,
  note          TEXT,
  txn_date      TEXT NOT NULL,                  -- '2026-12-06' 本地交易日
  txn_time      TEXT,                           -- 可空 'HH:MM'
  source        TEXT NOT NULL DEFAULT 'manual', -- manual | qq | web_parse_draft
  batch_id      TEXT,
  batch_index   INTEGER,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','void')),
  voided_at     TEXT,
  created_at    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
);
CREATE INDEX idx_tx_date  ON transactions(txn_date, status);
CREATE INDEX idx_tx_batch ON transactions(batch_id);

-- 分类
CREATE TABLE categories (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  direction TEXT NOT NULL CHECK (direction IN ('income','expense')),
  name      TEXT NOT NULL,
  sort      INTEGER NOT NULL DEFAULT 0,
  enabled   INTEGER NOT NULL DEFAULT 1,
  UNIQUE(direction, name)
);

-- 渠道身份（D8：绑定码由设置页生成，用户把码发给机器人完成绑定）
CREATE TABLE channel_identities (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  channel       TEXT NOT NULL,
  bot_id        TEXT NOT NULL,
  sender_openid TEXT NOT NULL,
  bind_code     TEXT,
  bind_code_expires_at TEXT,
  bound_at      TEXT,
  enabled       INTEGER NOT NULL DEFAULT 1,
  ledger_id     INTEGER NOT NULL DEFAULT 1,
  UNIQUE(channel, bot_id, sender_openid)
);

-- 入站事件（幂等键 = 渠道+机器人+会话+消息ID）
CREATE TABLE inbound_events (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  channel         TEXT NOT NULL,
  bot_id          TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  message_id      TEXT NOT NULL,
  sender_openid   TEXT NOT NULL,
  sent_at         TEXT,
  received_at     TEXT NOT NULL,
  status          TEXT NOT NULL DEFAULT 'received'
      CHECK (status IN ('received','processing','done','failed')),
  raw_text        TEXT,
  fail_reason     TEXT,
  retries         INTEGER NOT NULL DEFAULT 0,
  created_at      TEXT NOT NULL,
  UNIQUE(channel, bot_id, conversation_id, message_id)
);
CREATE INDEX idx_ev_status ON inbound_events(status, received_at);

-- 待确认草稿
CREATE TABLE pending_drafts (
  id               INTEGER PRIMARY KEY AUTOINCREMENT,
  draft_no         INTEGER NOT NULL UNIQUE,      -- #D12
  ledger_id        INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  payload          TEXT NOT NULL,                -- JSON
  status           TEXT NOT NULL DEFAULT 'open'
      CHECK (status IN ('open','resolved','cancelled')),
  reply_status     TEXT NOT NULL DEFAULT 'pending',
  created_at       TEXT NOT NULL,
  updated_at       TEXT NOT NULL
);

-- 回执队列
CREATE TABLE outbound_replies (
  id               INTEGER PRIMARY KEY AUTOINCREMENT,
  ledger_id        INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  draft_id         INTEGER REFERENCES pending_drafts(id),
  content          TEXT NOT NULL,
  status           TEXT NOT NULL DEFAULT 'queued'
      CHECK (status IN ('queued','sent','failed','dropped_window')),
  attempts         INTEGER NOT NULL DEFAULT 0,
  next_retry_at    TEXT,
  last_error       TEXT,
  created_at       TEXT NOT NULL,
  sent_at          TEXT
);
CREATE INDEX idx_rp_status ON outbound_replies(status, next_retry_at);

-- 运行时配置（D5：设置页在线管理，环境变量仅作首启种子）
CREATE TABLE settings (
  key       TEXT PRIMARY KEY,
  value     TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
