-- 0003_context_token: 微信 iLink 回复必需的会话上下文令牌
ALTER TABLE inbound_events ADD COLUMN context_token TEXT NOT NULL DEFAULT '';
