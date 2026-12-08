-- 0002_seed: 预置分类与默认配置
INSERT INTO categories (direction, name, sort, enabled) VALUES
  ('expense', '餐饮', 1, 1),
  ('expense', '交通', 2, 1),
  ('expense', '购物', 3, 1),
  ('expense', '居住', 4, 1),
  ('expense', '娱乐', 5, 1),
  ('expense', '医疗', 6, 1),
  ('expense', '日用', 7, 1),
  ('expense', '其他', 90, 1),
  ('expense', '待分类', 99, 1),
  ('income',  '工资', 1, 1),
  ('income',  '其他', 90, 1);

INSERT OR IGNORE INTO settings (key, value, updated_at) VALUES
  ('llm.effort', 'low', '2026-12-06T00:00:00Z'),
  ('llm.timeout_ms', '15000', '2026-12-06T00:00:00Z'),
  ('wechat.channel_version', '3.0.1', '2026-12-08T00:00:00Z'),
  ('retention.raw_days', '14', '2026-12-06T00:00:00Z'),
  ('retention.reply_days', '7', '2026-12-06T00:00:00Z');
