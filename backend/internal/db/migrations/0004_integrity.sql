-- 0004_integrity: 双实例重复入账防线 + 事件退避重试字段
-- 最后防线：同一入站事件最多产生一笔流水（多笔批次由 batch_id 关联、batch_index 区分）
CREATE UNIQUE INDEX IF NOT EXISTS idx_tx_event_uniq
  ON transactions(inbound_event_id, batch_index)
  WHERE inbound_event_id IS NOT NULL;

-- 事件退避重试：解析失败不再立即重取
ALTER TABLE inbound_events ADD COLUMN next_retry_at TEXT;
