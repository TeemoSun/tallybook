-- 0005: 删除悬空的 channel_identities 表（D8 绑定码方案已废弃；
-- 单用户应用身份由 settings 的 wechat.ilink_user_id 承载）
DROP TABLE IF EXISTS channel_identities;
