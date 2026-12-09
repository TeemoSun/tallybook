-- 0007: 模型工具化编排升级（2026-12-09）
-- 1) 待确认操作表：模型发起的删/改类写操作（撤销/修改/算账入账）先落这里，
--    用户在微信回「确认/取消」后由 worker 执行；30 分钟过期清理。
CREATE TABLE pending_ops (
  id               INTEGER PRIMARY KEY AUTOINCREMENT,
  op_no            INTEGER NOT NULL UNIQUE,      -- #O7（回执里展示给用户）
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  op_type          TEXT NOT NULL CHECK (op_type IN ('void','edit','record')),
  payload          TEXT NOT NULL,                -- JSON：void{seq} / edit{id,fields} / record{entries}
  summary          TEXT NOT NULL,                -- 预览文本（回执直接展示）
  status           TEXT NOT NULL DEFAULT 'pending'
      CHECK (status IN ('pending','confirmed','cancelled','expired','failed')),
  created_at       TEXT NOT NULL,
  updated_at       TEXT NOT NULL
);
CREATE INDEX idx_pending_ops_status ON pending_ops(status, op_no);

-- 2) 转账/还款/退款独立分类（按收支方向入账：花钱=支出，收钱=收入）
INSERT INTO categories (direction, name, sort, enabled) VALUES
  ('expense', '转账', 20, 1),
  ('expense', '还款', 21, 1),
  ('expense', '退款', 22, 1),
  ('income',  '转账', 20, 1),
  ('income',  '退款', 21, 1);
