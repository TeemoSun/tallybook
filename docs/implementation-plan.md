# TallyBook 自托管聊天记账系统 — 实施计划

版本：v1.3（2026-12-08）
状态：**已确认动工**，逐项交付：每完成一项即 commit 并 push，遇到需用户操作的阻塞点时暂停并向用户提问
上游文档：`自托管聊天记账系统 · 首版实施方案（Go）`（会话 2026-12-06）

**v1.3 变更（渠道重大调整）**：D11 放弃 QQ 渠道，改用**微信个人号官方 Bot API（iLink/ClawBot）**；网页扫码绑定（无需在微信平台注册任何账号/机器人）；协议客户端由后端直接实现（不依赖 OpenClaw 插件层）。M0/M1/M2 成果（账本/网页/解析引擎）不受影响，全部复用。

**v1.2 变更**：新增 D7（逐项交付+推送工作流）、D8（不导存量）、D9（绑定方向修正）、D10（移除应用内备份机制，由部署主机系统级定期快照承担）。

---

## 1. 已确认决策

| # | 决策项 | 结论 | 备注 |
| --- | --- | --- | --- |
| D1 | ~~QQ 收消息~~ → **D11 取代** | 见 D11 | QQ 方案整体废弃 |
| D2 | 解析用云端模型 | **glm-5.3-flash**，使用 OpenAI 兼容端点，思考强度 `reasoning_effort=low` | 实测结论见 §1.2；配置在线可改（D5） |
| D3 | 部署目标 | **支持 Docker 的 Linux x86_64 主机** | 发布 `linux/amd64` 镜像，通过反向代理提供同域 HTTPS |
| D4 | 交付节奏 | **逐项动工（已确认）**：完成一项 commit + push 一项；阻塞点暂停问用户 | 用户会按通知执行注册/审批类操作 |
| D5 | 运行时配置管理 | 模型端点/API Key/模型名/思考强度、QQ 凭证、保留期等全部放**网页设置页在线管理**，存 SQLite `settings` 表；环境变量仅作首次启动种子值 | Key 在 API 返回中打码；见 §10 |
| D6 | 管理页认证 | **应用不做账号密码登录**，认证边界在后台反向代理，由部署者开启认证 | 应用端口仅内网/容器可达，禁止直接暴露；安全约束见 §13 |
| D7 | 存量数据 | **不需要导入历史账单**，上线从零开始记 | 表结构预留 `source` 字段，将来可补导入 |
| D8 | QQ 绑定交互 | **网页生成一次性绑定码 → 用户用自己的 QQ 把码发给机器人 → 机器人确认完成绑定** | 码 6 位、10 分钟有效、单次使用；详见 §7.3 |
| D9 | 备份机制 | **应用内不内置任何备份/快照任务**，由部署主机自身的定期快照承担 | 数据目录须位于主机快照策略覆盖范围内；见 §11 |
| D11 | 聊天渠道 = **微信个人号官方 Bot API**（iLink/ClawBot） | 后端直接实现 iLink HTTP 协议（`ilinkai.weixin.qq.com`），**网页扫码绑定**，无需微信平台注册；不依赖 OpenClaw 插件层 | 协议依据 Tencent/openclaw-weixin `docs/protocol_zh_CN.md`（官方公开，面向对接开发者）；长轮询收消息、回复必须带 `context_token`（不能主动推送，匹配记账场景）；`-14` 会话过期自动暂停 1h 防风控；详见 §7 |

> v1.1 的"备份保留/backup.keep/backup-verify.sh"相关内容全部移除。

### 1.1 上游方案核实修正

| 原方案表述 | 核实结果 | 处理 |
| --- | --- | --- |
| `deepseek-flash` 非思考模式 | 非官方模型名；且 D2 已选定 glm-5.3-flash | 作废，见 D2 |
| WS / Webhook 二选一待定 | 官方管理端可切换两种方式；社区反映 WS 维护在弱化 | 维持"WS 先行 + Webhook 备用"，阶段一真机验证不可省 |
| 被动回复时效 | 单聊回复带原 msg_id 有效期 60 分钟、每条消息最多回复 4 次 | 回执重试总窗口收敛到 55 分钟内，超窗置 `dropped_window` |
| JSON Output | `response_format={"type":"json_object"}` 官方支持，但网关不严格硬保证 | 客户端自带围栏剥离 + 容错解析，金额证据后端复核 |

参考：[事件订阅与通知](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/interface-framework/event-emit.html) · [Webhook 方式](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/webhook.html) · [发送单聊消息](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages.post.html) · [botgo SDK](https://github.com/tencent-connect/botgo)

### 1.2 模型实测结论（2026-12-06，脚本 `scripts/model-probe.py`）

对 12 个记账解析用例（单笔/相对日期/收入/多笔/合计/总价歧义/缺金额/计划/退款/转账/中文数字/复杂日期）× 4 种思考配置实测：

| 配置 | 延迟 | 思考 token | 结论 |
| --- | --- | --- | --- |
| 默认（自动思考） | 2.0–10.0s | 108–872 | 「一共35」例 10s/912tok 且 amount_evidence 为空串，低强度反而更稳 |
| **`reasoning_effort=low`（采用）** | **1.1–1.7s** | ≈0–76 | 12/12 有效 JSON、evidence 全部正确、无围栏 |
| `thinking:{enabled,effort:low}` | 1.6–7.0s | 33–563 | 网关接受但效果接近默认，不用 |
| `thinking:{type:disabled}` | 1.2–1.7s | ≈37–77 | 速度相当，作为设置页 off 档 |

- 每次解析约 **250 输入 + 60 输出 token**；系统提示词必须每请求自包含（无状态接口不共享上下文）。
- 网关对 `json_object` 非硬保证（松散提示词下出现过 ``` 围栏）；正式提示词下未见围栏，客户端仍保留剥离兜底。
- `amount_evidence` 后端必须在原文中复核并重新解析，实测中低强度下 evidence 质量良好，但校验不放松。

---

## 2. 总体架构

```mermaid
flowchart TD
    Proxy["反向代理（HTTPS 和认证）"] --> Web["网页(React, go:embed)"]
    Web --> API["webapi: 管理 API"]
    QQ["手机 QQ 私聊"] -->|WS Gateway 出站连接| Channel["channel: 渠道适配\nqqbot(WS) / qqbot-webhook(备)"]
    Channel --> Inbox["inbox: 事件持久化与去重\n[事务A] INSERT OR IGNORE"]
    Inbox --> Worker["inbox: 单后台 worker\n[事务B] received→processing"]
    Worker --> Parse["parsing: 解析编排\n撤销硬指令本地直判 → 其余一律云端模型(事务外) → 失败降级本地兜底"]
    Parse --> Ledger["ledger: 账本服务\n网页与渠道共用同一套校验"]
    Parse -->|提交流水+状态+回执| Commit["[事务C] 单短事务原子提交"]
    Commit --> Reply["outbound_replies 回执队列\nworker [事务D] QQ发送(事务外)"]
    Reply --> Channel
    API --> Ledger
    Settings["settings 表\n(模型/QQ/保留期, 设置页在线改)"] -.-> API
    Settings -.-> Parse
    Settings -.-> Channel
    Ledger --> DB[("SQLite WAL\nmodernc.org/sqlite")]
    Snap["数据容灾 = 部署主机系统级定期快照(D9)"] -.-> DB
```

单进程单二进制：`webapi` + `channel` + `inbox worker` 同进程运行；所有并发共享一个 `*sql.DB`（WAL 模式，`busy_timeout` 5s）。**无登录状态**：设置变更即时生效（模型客户端与渠道连接器从 `settings` 表热加载，保存后重建实例）。

---

## 3. 仓库结构与工程约定

```
tallybook/
├── backend/
│   ├── cmd/tallybook/main.go          # 入口：装配 config→db→ledger→parsing→inbox→webapi
│   └── internal/
│       ├── config/                    # 环境变量（仅 DATA_DIR/LISTEN_ADDR/种子值，§10）
│       ├── db/                        # 打开/WAL/迁移
│       │   ├── db.go migrate.go
│       │   └── migrations/0001_init.sql …
│       ├── settings/                  # 运行时配置服务（§10）：读缓存 + 保存失效 + 敏感项打码
│       ├── ledger/                    # 账本领域服务（无 HTTP/渠道依赖）
│       │   ├── transaction.go category.go csv.go errors.go
│       ├── parsing/
│       │   ├── pipeline.go intent.go amount.go dateexpr.go
│       │   ├── llm/
│       │   │   ├── client.go          # OpenAI 兼容客户端：从 settings 构建，支持热更新
│       │   │   └── schema.go          # 请求/响应结构体 + 围栏剥离 + 本地校验
│       │   └── pipeline_test.go       # 表驱动测试（全部示例+边界）
│       ├── channel/
│       │   ├── channel.go             # InboundEvent / Replier / Connector 接口
│       │   └── qqbot/
│       │       ├── ws.go api.go webhook.go bind.go
│       ├── inbox/                     # inbox.go worker.go reply_worker.go
│       ├── webapi/
│       │   ├── router.go settings_handlers.go tx_handlers.go stats_handlers.go
│       │   ├── overview_handlers.go parse_try.go draft_handlers.go
│       │   └── middleware.go          # JSON 编码 / 日志 / Sec-Fetch-Site 检查（§13）
│       └── web/web.go                 # go:embed 前端产物 + SPA fallback
├── frontend/                          # React + TS + Vite + Semi Design（无登录页）
│   └── src/pages/{transactions,overview,settings}/
├── scripts/model-probe.py             # 模型探测脚本（已交付）
├── deploy/                            # Dockerfile compose.yaml
├── docs/
├── .env.example / .env(gitignored)    # 本地开发种子值
└── Makefile                           # migrate-new / test / build / image / run / check
```

环境准备（M0）：安装项目所需的 Go 版本，测试与前端构建采用低并行度；Docker 仅用于产物镜像构建。代码约定：Go 标准库优先，第三方仅 `modernc.org/sqlite`、QQ `botgo`（M3 引入）；时间戳 UTC 存储，业务日期 Asia/Shanghai `2006-01-02`；金额一律 `int64` 分。

---

## 4. 数据模型（迁移 0001 全量 DDL 草案）

```sql
-- 流水
CREATE TABLE transactions (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  seq           INTEGER NOT NULL UNIQUE,        -- 用户可见编号 #128
  ledger_id     INTEGER NOT NULL DEFAULT 1,
  direction     TEXT NOT NULL CHECK (direction IN ('income','expense')),
  amount_cents  INTEGER NOT NULL CHECK (amount_cents > 0 AND amount_cents <= 9999999),
  currency      TEXT NOT NULL DEFAULT 'CNY',
  category_id   INTEGER REFERENCES categories(id),   -- NULL = 待分类
  payment_method TEXT, note TEXT,
  txn_date      TEXT NOT NULL,                  -- '2026-12-06' 本地交易日
  txn_time      TEXT,                           -- 可空 'HH:MM'
  source        TEXT NOT NULL DEFAULT 'manual', -- manual | qq | web_parse_draft
  batch_id TEXT, batch_index INTEGER,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','void')),
  voided_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE INDEX idx_tx_date ON transactions(txn_date, status);
CREATE INDEX idx_tx_batch ON transactions(batch_id);

-- 分类（预置：支出[餐饮 交通 购物 居住 娱乐 医疗 日用 其他 待分类] 收入[工资 其他]）
CREATE TABLE categories (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  direction TEXT NOT NULL CHECK (direction IN ('income','expense')),
  name TEXT NOT NULL, sort INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  UNIQUE(direction, name)
);

-- 渠道身份
CREATE TABLE channel_identities (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel TEXT NOT NULL, bot_id TEXT NOT NULL, sender_openid TEXT NOT NULL,
  bind_code TEXT, bind_code_expires_at TEXT, bound_at TEXT,
  enabled INTEGER NOT NULL DEFAULT 1, ledger_id INTEGER NOT NULL DEFAULT 1,
  UNIQUE(channel, bot_id, sender_openid)
);

-- 入站事件（幂等键 = 渠道+机器人+会话+消息ID）
CREATE TABLE inbound_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel TEXT NOT NULL, bot_id TEXT NOT NULL,
  conversation_id TEXT NOT NULL, message_id TEXT NOT NULL,
  sender_openid TEXT NOT NULL,
  sent_at TEXT, received_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'received'
      CHECK (status IN ('received','processing','done','failed')),
  raw_text TEXT, fail_reason TEXT, retries INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  UNIQUE(channel, bot_id, conversation_id, message_id)
);
CREATE INDEX idx_ev_status ON inbound_events(status, received_at);

-- 待确认草稿
CREATE TABLE pending_drafts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  draft_no INTEGER NOT NULL UNIQUE,              -- #D12
  ledger_id INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  payload TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','resolved','cancelled')),
  reply_status TEXT NOT NULL DEFAULT 'pending',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);

-- 回执队列
CREATE TABLE outbound_replies (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ledger_id INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  draft_id INTEGER REFERENCES pending_drafts(id),
  content TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'queued'
      CHECK (status IN ('queued','sent','failed','dropped_window')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_retry_at TEXT, last_error TEXT,
  created_at TEXT NOT NULL, sent_at TEXT
);
CREATE INDEX idx_rp_status ON outbound_replies(status, next_retry_at);

-- 运行时配置（D5：设置页在线管理）
CREATE TABLE settings (
  key         TEXT PRIMARY KEY,      -- 'llm.base_url' / 'llm.api_key' / ...
  value       TEXT NOT NULL,         -- 敏感值原样存储（数据目录在主机本机磁盘，受磁盘权限与主机快照访问控制保护）
  updated_at  TEXT NOT NULL
);
-- 键清单：
--   llm.base_url, llm.api_key, llm.model, llm.effort(off|low|medium|high), llm.timeout_ms
--   qq.app_id, qq.app_secret, qq.transport(ws|webhook)
--   retention.raw_days, retention.reply_days
```

v1.0 中的 `sessions` 表已删除（D6 无应用登录）。迁移机制：编号 SQL 顺序执行 + `PRAGMA user_version`，启动自动升级，失败拒绝启动。

---

## 5. 核心流程与事务边界

### 5.1 入站事件 → 入账 → 回执

```
QQ WS 收到 C2C_MESSAGE_CREATE
 └─[事务A] INSERT OR IGNORE inbound_events(...)，status='received'
     └─ 幂等键冲突 → 丢弃（平台重推）；连发两条同文 → message_id 不同 → 各自成事件
 inbox worker（单 goroutine）
 └─[事务B] 取最旧 received → 置 processing
     ├─ 身份未绑定 → 见绑定流程（§7.3）
     ├─ 本地意图命中（查询/撤销/草稿回复）→ 调 ledger/parsing，事务外
     ├─ 其余 → 调模型（事务外，超时默认 15s，重试 ≤2）
     └─[事务C] 单短事务原子提交：transactions / pending_drafts 写入（seq、draft_no 在此分配）
          + inbound_events.status='done' + outbound_replies 入队
        解析不可恢复失败 → 事件回 'received' 并 retries+1，≥3 次置 failed（网页可见，可手记）
 回执 worker
 └─[事务D] 取 queued 且 next_retry_at 到期 → 事务外调 QQ REST（带原 msg_id）
     ├─ 成功 → 'sent'
     └─ 失败 → attempts+1，退避 5s/30s/5m/30m，attempts≥4 或距创建 >55min → dropped_window
```

### 5.2 重启恢复

启动序列：跑迁移 → 遗留 `processing` 复位 `received` → `queued` 回执按 next_retry_at 续跑 → 从 settings 构建模型客户端与渠道连接器 → 启动 WS → 起各 worker。事务 C 保证不存在"半笔"。

### 5.3 seq / draft_no 分配

事务 C 内 `SELECT COALESCE(MAX(seq),0)+1`；SQLite 写锁串行化保证竞争安全。已提交流水回执失败重发沿用原编号。

---

## 6. 解析引擎（三层漏斗，目标"零误写"）

### 6.1 层级

| 层 | 职责 | 失败处理 |
| --- | --- | --- |
| L1 本地意图（确定性，无模型） | 硬指令：`撤销 #N`（含「删掉/取消 #N」，落待确认）；`确认`/`取消`（应答 pending_ops，本地直判不进模型）。查询、纯金额补充与旧绑定码指令**均不走 L1**（2026-12-09 二次修订；微信 ClawBot 为协议级一对一绑定，旧 D8 绑定码指令已删除） | 不命中 → L3/L2 |
| L3 云端模型（glm-5.3-flash，`reasoning_effort=low`，可配置） | 未命中 L1 的消息优先走 L3。模型可调用只读工具 `search_transactions`/`month_stats`/`get_stats`/`top_transactions`/`daily_breakdown`/`monthly_trend`/`note_stats`/`weekday_stats`/`list_categories`（≤4 轮，一轮可并行多调用，超限强制出裁决），输出结构化意图 record/query/void/edit/clarify/help/out_of_scope。工具结果里的派生数字（均值/占比/环比/峰值/大额计数）全部后端算好，模型只引用不计算（2026-12-11 agent 化扩展）。query 由模型查工具后组织回答；统计口径填 `stats` 字段（period=month\|quarter\|year\|all\|range + value 或 start_date/end_date + direction + include/exclude_categories + min_amount；旧 `month` 字段兼容保留），后端经 `statsScopeFromModel` 复核（非法期间/不存在分类 → clarify；min_amount 必须是用户原话子串，否则回退默认阈值——查询参数也不接受模型凭空给值）。多维度问题模型可输出 `reply` 自由结构（headline/sections[kind=table\|bullets\|paragraph]/followup），后端按 kind 白名单渲染转义钳制，非法结构回退标准表格。系统提示词含当前时刻+星期几与最近 4 周区间表、回复规范（数字只引用/查不到直说/≤25 行）与 5 个场景配方（大额盘点/Top N/月度报告/趋势对比/星期事项）。void/edit 由模型定位 seq，后端转待确认（pending_ops）；算账金额（computed）转待确认并展示算式；help 用于询问功能或用法，由后端直接返回固定帮助文案。模型负责条目备注和分类，后端通过 `canonicalCategory` 白名单收敛（转账/还款/退款按收支方向及对应分类入账）。计划归 out_of_scope，补充信息走 clarify 闭环。 | 超时/空/坏 JSON 重试 ≤2，仍失败 → 降级 L2 本地兜底 |
| L2 本地金额与日期（兜底） | 仅在模型未配置或调用失败时执行。精确识别 `help`、`/help`、`帮助`，回复同一份用法；统计查询走本地口径识别（`isQueryStats`：本月/X月/去年12月/今年/去年/季度/本周/上周/上上周/近N天/全部 + 收支方向，2026-12-11 升级）；纯金额走 `matchReplyIntent`；中文数字+小数+元角分；`一共` 合并；`两瓶…3元` 总价歧义检测；相对日期（含「刚刚/刚才」=今天）以 `sent_at` 锚定 Asia/Shanghai。转账/还款/退款兜底暂维持「不入账」提示（模型在位时才入账） | 模型失败且本地可解析 → 正常入账；本地也无法解析 → pending_draft |

后端复核：直接入账或直接给出修改金额时，`amount_evidence` 必须是原文连续子串且可解析出正分数；整串不可解析时允许在证据片段内提取金额 token 再解析（token 仍是原文子串）。算账改账时，后端解析算式末尾的结果金额，回执同时展示算式和结果，把同一金额以整数分保存在待确认操作中，确认后才应用。direction/txn_date 本地锚定与校验；模型备注经 `clampNote` 钳制（≤16 字）。

### 6.2 模型响应契约（`response_format=json_object`，提示词每请求自包含）

```json
{
  "intent": "record | query | void | edit | clarify | help | out_of_scope",
  "items": [{
    "amount_evidence": "28.5",
    "direction_hint": "expense|income|unknown",
    "category_hint": "餐饮",
    "payment_hint": "支付宝",
    "time_expression": "昨天",
    "note": "午饭"
  }],
  "total_group": {"evidence": "一共35", "item_notes": ["午饭","咖啡"]},
  "stats": {
    "period": "month|quarter|year|all|range",
    "value": "2026-11 或 2026-Q4 或 2025",
    "start_date": "2026-11-30",
    "end_date": "2026-12-06",
    "direction": "income|expense 或空",
    "include_categories": ["餐饮","交通"],
    "exclude_categories": ["转账"],
    "min_amount": "100（大额阈值，必须是用户原话子串，否则回退默认）",
    "with_avg": false
  },
  "reply": {
    "headline": "12月大额盘点",
    "sections": [{"kind":"table|bullets|paragraph","title":"","rows":[["…"]],"items":[],"text":""}],
    "followup": "要看 Top 5 吗？"
  },
  "clarify": "3 元是总价，还是每瓶 3 元？",
  "scope_note": "out_of_scope 说明",
  "month": "2026-11（旧字段兼容，优先用 stats）",
  "seq": 5,
  "edit": {"amount_evidence": "35", "note": "", "category_hint": "", "direction_hint": "", "time_expression": "", "computed": false, "math_note": ""},
  "note": "给用户的补充说明"
}
```

`stats` 仅 intent=query 时填写（2026-12-11 扩展）：period 与 start_date/end_date 二选一（常规月/季/年用 period+value；「上周」「12-01 到 12-05」等相对/碎片时间用 range 起止日期）；include/exclude_categories 互斥且各 ≤5 个，「待分类」仅在剔除中有语义。后端复核口径（`tz.ValidatePeriod` + 分类存在性校验）后执行 `ledger.RangeStats`，非法口径与不存在的分类一律 clarify，不静默改口径。`min_amount` 是零误写对查询参数的延伸：必须是用户原话的数字子串且本地可解析，否则丢弃回退默认阈值。旧 `month` 字段仍兼容（回退为月口径）。

`reply` 是多维度问题的自由回复结构（可选；简单问答仍走 note）：kind 白名单 table/bullets/paragraph，后端渲染转义并钳制（≤5 分区、表 ≤8 行、文本 ≤120 字）；非法结构整体拒绝回退标准月结表。工具结果里的派生数字（均值/占比/环比/峰值）全部后端算好，提示词规定模型只原样引用。大额入账提醒（被动触点）不入模型裁决：入账事务内按 `stats.big_amount_cents` 阈值计数追加一句提示。

记账条目和 `edit` 都支持 `"computed": true` + `"math_note": "3瓶×2.5元=7.5元"`。后端创建待确认操作，让用户核对算式后再入账或改账。算账改账的 `math_note` 必须以等号和可解析的正金额结尾；提供的 `amount_evidence` 必须来自原文，可以是单价或数量。算式无有效结果或证据与原文不符时转 `clarify`。

直接入账时，任一条目的金额证据校验失败则整批转 `clarify`。direction/txn_date/分类本地锚定与校验；`help` 和 `out_of_scope` 仅发文字回执；字段类型/枚举不合法视为无效响应走重试；围栏剥离兜底（§1.2）。

### 6.3 测试用例集（表驱动，进 CI）

上游 §3 全部 11 例 + 边界：0 元、100000 元超上限、`三十四块五毛`、`12月3号打车20`、`上周五吃饭55`、`转给他500`、`还信用卡2000`、空文本、纯 emoji、模型坏 JSON/超时桩（httptest 模拟）。统计口径回归（2026-12-11 扩展，`TestPipelineStatsOrchestration` + 真模型用例）：年度/季度/上周/上上周/近N天、include/exclude 分类、不存在的分类与坏口径 → clarify、旧 `month` 字段兼容。验收：**歧义用例零误写**。探测脚本 `scripts/model-probe.py` 保留作为线上模型回归工具。

---

## 7. 微信渠道设计（D11：iLink Bot API）

### 7.1 接口抽象（保留原设计，channel="wechat"）

```go
type InboundEvent struct {
    Channel, BotID, ConversationID, MessageID, SenderOpenID string
    SentAt     *time.Time        // create_time_ms
    ReceivedAt time.Time
    Text       string            // item_list type=1 拼接
    ContextToken string          // 回复必需，随事件落库
}
type Connector interface { Start(ctx) error; Healthy() bool; LastEventAt() *time.Time }
type Replier interface { Reply(ctx, InboundEvent, text string) error }
```

### 7.2 iLink 协议客户端（`internal/channel/wechat`）

依据官方协议文档（HTTP JSON，默认 base `https://ilinkai.weixin.qq.com`）：

| 操作 | 方法与路径 | 说明 |
| --- | --- | --- |
| 获取绑定二维码 | `POST /ilink/bot/get_bot_qrcode?bot_type=3` | body `{"local_token_list":[]}`（本人绑定）；展示 `qrcode_img_content` |
| 轮询扫码状态 | `GET /ilink/bot/get_qrcode_status?qrcode=...` | 长轮询 35s；`wait/scaned/confirmed/expired/need_verifycode/verify_code_blocked`；`confirmed` 返回 `bot_token, ilink_bot_id, baseurl, ilink_user_id` |
| 长轮询收消息 | `POST /ilink/bot/getupdates` | `get_updates_buf` 游标回传；`msgs[]` 含 `message_id/create_time_ms/from_user_id/context_token/item_list` |
| 发送文本 | `POST /ilink/bot/sendmessage` | `msg{to_user_id, client_id, message_type:2, message_state:2, context_token, item_list:[{type:1,text_item:{text}}]}` |
| 输入状态 | `POST /ilink/bot/getconfig` + `sendtyping` | 可选 |
| 生命周期 | `POST /ilink/bot/msg/notifystart|notifystop` | 连接建立/停止时调用 |

公共请求头：`AuthorizationType: ilink_bot_token`、`Authorization: Bearer <bot_token>`、`X-WECHAT-UIN`（随机 uint32 十进制转 base64）、`iLink-App-Id: bot`、`iLink-App-ClientVersion`（按 `0x00MMNNPP` 编码）；鉴权请求带 `base_info{channel_version, bot_agent}`。`channel_version` 跟随官方 openclaw-weixin 插件当前版本（三段数字，可带后缀），避免版本门槛。

### 7.3 网页扫码绑定（D11 核心）

```
设置页【微信渠道】→ 点【扫码绑定】
→ 后端创建 bind session（goroutine）：POST get_bot_qrcode → 生成二维码 PNG 返回前端展示
→ 后端循环 GET get_qrcode_status（35s 长轮询；expired 自动换码 ≤3 次）
   前端每 2s 查 /api/wechat/bind/status 显示：等待扫码 / 已扫码 / 需要输入 PIN / 成功 / 失败
   need_verifycode → 前端弹输入框，用户填手机上显示的数字 → 下次轮询带 verify_code
→ confirmed：bot_token/baseurl/ilink_bot_id/ilink_user_id 写 settings（token 打码）
   + channel_identities 落行（单用户：扫码人即账本主人，自动绑定）
   + notifyStart → 启动收消息循环
```

- 重绑定/换绑：重新走同一流程；`bot_token` 失效（-14 或 401）时渠道状态置"已断开，请重新扫码"。
- 二维码渲染：后端 `skip2/go-qrcode`（纯 Go）把 `qrcode_img_content` 渲染为 PNG。

### 7.4 收发闭环（复用 inbox 架构）

```
getupdates 长轮询 goroutine
 └─ 每条 msg → [事务A] INSERT OR IGNORE inbound_events(channel='wechat', bot_id=ilink_bot_id,
     conversation_id=session_id, message_id, context_token) —— 幂等
 worker（单 goroutine，事务B/C/D 与原设计完全一致）
 └─ parsing.Pipeline.ParseMessage → ledger 入账/草稿 → outbound_replies 入队
 回执 worker → sendmessage（带该事件落库的 context_token）
```

- 回复窗口：iLink 无 60 分钟硬限制，但 `context_token` 随会话过期；回执退避策略保留（5s/30s/5m），-14/401 → 停止队列并置渠道"需重扫"。
- 回执格式（2026-12-09 真机实测后确定）：微信客户端对 Bot 文本消息按 Markdown 渲染，回执采用「加粗标题 + 列表项 + 金额加粗」（入账）与「Markdown 表格」（月度查询）；回显用户原文（备注/分类等）必须经 `parsing.EscapeMD` 转义——`* _ #` 等不转义会被客户端当格式标记吞掉（实测 `3*4*5` 被渲染成斜体 345），反斜杠转义受支持。发送层仍是 `text_item` 纯文本通道，无独立 Markdown 消息类型。主动（不带 context_token）连发会触发服务端限频（ret=-2），回执走会话内回复不受影响。
- `-14`（会话过期）：立即停止轮询，暂停 1h 后尝试恢复；恢复失败保持"需重扫"状态。绝不高频重试。
- `-14`（会话过期）：立即停止轮询，暂停 1h 后尝试恢复；恢复失败保持"需重扫"状态。绝不高频重试。
- 群聊消息（`group_id` 非空）首版忽略（单人记账用私聊）。

### 7.5 风险与边界（诚实评估）

- iLink 是官方授权通道（有服务条款、专用域名、公开协议文档），远优于 Web/iPad/Hook 等逆向方案；但腾讯保留管控权，协议层就设计了 -14 暂停机制。
- 本项目使用模式（单用户、低频、被动回复、不发群发）为最低风险用法。
- `channel_version` 过高会被拒：实现为可配置项 + 跟随官方插件版本的默认值。
- 不能主动推送：月结提醒等推送类功能不可做（需用户先发消息）——写入产品约束。

## 8. Web API 规格（`/api`，无应用登录，认证边界在反代 D6）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/transactions?month=&direction=&category=&q=&cursor=` | 分页流水 |
| POST | `/api/transactions` | 手动新增 |
| PUT | `/api/transactions/{id}` | 修改 |
| POST | `/api/transactions/{id}/void` | 撤销（软删） |
| GET | `/api/stats?period=&value=&start_date=&end_date=` | 任意期间收支统计：period=month\|quarter\|year\|all\|range（缺省 month；旧 `month=` 参数兼容等价 period=month&value=month）。响应含 period 口径、收支/结余/笔数、双向分类占比与分类筛选口径说明（`ledger.RangeStats`） |
| GET | `/api/insights?period=&value=` | 洞察聚合：支出/收入均值、大额摘要（阈值 `stats.big_amount_cents`，默认 100 元）、日均与单日峰值、近 3 月趋势（all 口径省略）、事项 Top5、星期分布——派生数字全部后端算好 |
| GET | `/api/export.csv?month=` | UTF-8 BOM CSV |
| GET/POST/PUT | `/api/categories` | 分类维护 |
| GET | `/api/overview` | 渠道健康、最后收消息、待处理数、最近错误 |
| GET | `/api/drafts` / POST `/api/drafts/{id}/resolve` | 待确认草稿列表 / 补全入账 |
| GET | `/api/settings` | 运行配置；**敏感项打码**（如 `***H8VK`，只露末 4 位） |
| PUT | `/api/settings` | 保存配置；secret 字段缺省/空 = 保持不变；保存后热重建模型客户端与渠道连接器 |
| POST | `/api/settings/test-llm` | 用当前配置发一次真实解析探测，返回延迟与校验结果 |
| POST | `/api/settings/test-qq` | QQ 凭证连通性测试（获取 token） |
| POST | `/api/wechat/bind/start` | 开始扫码绑定：返回二维码 PNG + session id |
| GET | `/api/wechat/bind/status` | 绑定会话状态（等待扫码/已扫码/need_verifycode/成功/失败） |
| POST | `/api/wechat/bind/verify` | 提交 PIN 数字（need_verifycode 时） |
| POST | `/api/wechat/unbind` | 解绑（notifyStop + 清 token） |
| POST | `/api/parse-try` | 解析试金石（不写库） |
| GET | `/healthz`（进程+DB）/ `/readyz`（含 QQ 状态） | 健康检查，建议仅内网可达 |

---

## 9. 前端（React + TS + Vite，响应式，无登录页）

> 实施修订（2026-12-09，前端改版落地）：视觉方向替换为**纸白账册**——纸白底、墨色排版、低饱和青墨强调；层级靠实底顶栏、日组分隔线与金额列的机械对齐，拒绝卡片堆叠、毛玻璃、底部标签栏与悬浮按钮。完整契约见 `DESIGN.md` 与 `.impeccable/surfaces/app.md`；`tokens.css` 语义变量是唯一颜色来源。仍无运行时依赖（gzip ~66KB），暗色跟随系统，`?theme=dark|light` 为测试开关。

路由（hash 路由，空 hash 打开流水；有效站内路径可复制/刷新/前进/后退）：
- **流水** `#/transactions`：连续账页——标题和操作 → 月份 → 月结 → 按日分组记录（桌面"编号/事项/时刻/金额"四列，手机紧凑两列）；带文字的"记一笔"入口；编辑/新增共用响应式面板（桌面 560px 居中、手机全屏）；撤销行保留原编号；按 ID 游标分页，日组小计区分"已加载小计/当日净额"。流水与概览共享当前选中月。
- **待处理** `#/transactions/pending`：待补全草稿（#D编号，选方向+金额+备注入账）与失败消息（重新排队）两组独立取数、独立重试；页面可见时约每 15 秒刷新。
- **月度概览** `#/overview`：月结横带（结余为唯一大数字）+ 支出/收入分类条（分母为同方向总额的真实占比，极小占比显示 <0.1%）+ 按月 CSV 导出。
- **设置** `#/settings`：目录页只负责找入口（微信记账/账本管理/系统三组）；五个子页 `#/settings/wechat|model|categories|retention|status`：
  - 微信连接：状态置顶（已连接/需要重新扫码/未连接/状态暂不可用）→ 页内扫码绑定区（216px 二维码、1.5s 绑定节奏轮询、PIN 输入、重新获取二维码、关闭扫码界面）→ 已连接时页尾解绑（确认框默认聚焦取消）。QR 会话过期/失败撤下旧码；无服务端取消接口，界面关闭只结束本地流程。
  - 模型解析：连接配置 → 高级设置（默认折叠显示当前值）→ 验证解析（测试连接 + 试解析预览，JSON 收进"查看技术详情"）。保存只提交变更字段（secret 空串=保持不变）；测试使用服务端已保存配置，有未保存修改时提示先保存。
  - 流水分类：支出/收入切换 + 新增（UTF-8 20 字节上限）；列表先启用后停用；行进入管理面板做停用/启用/删除，删除被引用时服务端拒绝并给"停用分类"入口；读取 `include_disabled=1`。
  - 消息保留：原文/回执两项 1–365 整数；缩短期限即时提示旧记录可能在后续清理时被移除。
  - 运行状态：微信连接与最后收消息 → 三行队列（等待处理/待补全/待发回执）→ 失败消息入口 → 最近连接错误（长文可展开）；可见时约每 10 秒刷新。

设置表单走基线/草稿模型（`useSettingsGroup`）：只提交变更键、保存成功以 PUT 返回值刷新基线并清空密钥输入；返回/一级导航/浏览器后退共享未保存守卫（继续编辑/放弃修改）。金额解析 0.01–99,999.99 两位小数；时间戳展示统一北京时间。构建产物 `go:embed`；SPA fallback；`/api` 同域由反向代理统一 HTTPS + 认证。

---

## 10. 配置与密钥（D5/D6）

**运行时配置（settings 表，设置页在线改，保存即热生效）**：

| 键 | 默认 | 说明 |
| --- | --- | --- |
| `llm.base_url` | — | OpenAI 兼容端点，例如 `https://llm.example.com/v1` |
| `llm.api_key` | — | 打码返回 `***` + 末 4 位；PUT 缺省不改 |
| `llm.model` | — | 当前 `glm-5.3-flash` |
| `llm.effort` | `low` | `off`→`thinking:{type:disabled}`，`low/medium/high`→`reasoning_effort` |
| `llm.timeout_ms` | 15000 | 单次解析超时 |
| `wechat.bot_token` / `wechat.baseurl` / `wechat.ilink_bot_id` / `wechat.ilink_user_id` | — | 扫码绑定后写入；token 打码，PUT 缺省不改 |
| `wechat.channel_version` | 跟随官方插件 | iLink 上报版本，过高会被拒 |
| `retention.raw_days` / `retention.reply_days` | 14 / 7 | 清理任务按此执行（仅清理原文与回执记录，非备份） |

**环境变量（仅进程级 + 首次启动种子值；种子只在对应 settings 键不存在时写入，之后以设置页为准）**：

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `DATA_DIR` | 是 | SQLite 数据目录（容器内 `/data`，卷挂载；须位于主机快照策略覆盖范围） |
| `LISTEN_ADDR` | 否 | 默认 `:8080`，**仅内网/容器网络可达** |
| `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` / `LLM_EFFORT` | 否 | 首启种子；本地开发放 gitignored `.env` |
| ~~`QQ_APP_ID` / `QQ_APP_SECRET`~~ | — | 已随 QQ 渠道废弃 |
| `TZ_NAME` | 否 | 固定 `Asia/Shanghai`（tzdata 编译进二进制） |

运行日志只记事件编号、状态、耗时；不落密钥、不落 openid 全文、业务正文仅存待处理窗口（`raw_text` 14 天清理）。

---

## 11. 部署（x86_64 Docker 主机）

多阶段 Dockerfile：`node:22-alpine` 使用 `frontend/package.json` 锁定的 pnpm 构建前端 → `golang:1.27-alpine` `CGO_ENABLED=0 GOARCH=amd64` 编译（embed 前端 + `time/tzdata`）→ `distroless/static-debian12:nonroot`，目标 < 30MB。CI 统一使用同一 pnpm 版本，验证容器能提供首页和 JavaScript 后发布 `linux/amd64` 镜像。

compose 单服务：volume 挂 `DATA_DIR`、日志轮转 10mb×3、nonroot、HEALTHCHECK `/healthz`。

**反向代理路由规划（D6）**：
- `/`（管理页 + `/api`）→ 反向代理启用认证后将请求转发至容器 `:8080`；
- `/qq/callback`（若启用 Webhook）→ **豁免认证**独立发布，由 ed25519 验签保护；
- 容器端口不得直接发布到公网，应用自身无第二道认证，这是明确的安全边界（§13）。

**数据容灾（D9）**：应用不内置备份任务。`DATA_DIR`（SQLite 主库 + WAL）必须放在部署主机快照策略覆盖的目录内，由主机定期快照兜底；部署核对清单包含"数据目录在快照覆盖范围内"检查。SQLite WAL 模式下快照可能捕到半写状态，主机快照作为容灾手段可接受（丢失窗口 = 快照间隔）；如需强一致快照，二期可加手动触发的 backup 按钮。

部署后核对清单：数据目录 nonroot 读写且在快照覆盖范围内、空闲内存、日志轮转、镜像/二进制大小记录、外网直连 8080 不可达。

---

## 12. 观测与健康

`/healthz`（进程 + DB 可写）与 `/readyz`（含 `Connector.Healthy()`）分开；overview 页可见最后收消息时间、WS 状态、待处理数量、最近错误；QQ/模型不可用时网页记账不受影响；设置页【测试连接】可即时验证模型/QQ 配置。

---

## 13. 安全要点（D6 无应用登录后的边界）

1. **认证由反向代理负责**：应用仅监听容器/内网端口；主机上禁止将 `:8080` 直接发布公网；管理页认证（basic auth 等）由反向代理提供。
2. `/qq/callback` 是唯一豁免反代认证的路径，由 ed25519 验签保护（验签即身份）；管理路由不得混入该前缀。
3. CSRF 纵深防御：变更类 API 校验浏览器自动携带的 `Sec-Fetch-Site`，明确 `cross-site` 一律拒绝；缺失放行（部分浏览器内核在非安全上下文/不支持 Fetch Metadata 时不携带该头，2026-12-09 真机回归发现原"缺失即拒"会挡掉正常保存）。反向代理仍负责认证，缺失场景由"8080 不出公网 + 反代认证"兜底。
4. 敏感配置打码：settings GET 对 `api_key`/`app_secret` 只露末 4 位；PUT 缺省不改；日志与错误信息不含密钥。
5. SQL 全参数化；回执中文案中的用户原文经 `parsing.EscapeMD` 转义（防微信 Markdown 吞字符）后再入队，CSV 导出走同一路由（反代认证保护）。
6. DB 文件含密钥原文：数据目录权限在主机侧收紧，主机快照的访问权限同样需管控（doc 部署核对项）；如需更高保障，二期可加 env 主密钥对称加密 settings 值。

---

## 14. 里程碑与验收

| 阶段 | 内容 | 完成条件 | 前置 |
| --- | --- | --- | --- |
| M0（0.5d） | Go 环境、骨架、迁移框架、Makefile、`.env` 种子 | `make check` 绿 | 已动工 |
| M1（2-3d） | 基础账本 + API + 三页网页（含设置页/配置热更新） | 手机新增/编辑/撤销；统计=导出；改模型配置即时生效且 Key 打码 | 无 |
| M2（2-3d） | 解析引擎 + 全量测试 + 试金石页 | §6.3 全部用例通过；歧义零误写；glm-5.3-flash 真连回归（probe 脚本） | 无（D2 已定） |
| M3（2-3d） | 微信闭环：iLink 客户端、扫码绑定、收发队列、-14 处理 | 手机微信发一句入账回编号；同事件重放只记一次；同文两条各记一笔；重启恢复；断开需重扫提示 | 无外部前置（手机微信 iOS 8.0.70+ 即可） |
| M4 | Docker 主机部署 + 验收记录 | compose 起服务；核对清单全过；反向代理认证生效 | M1-M3、反向代理配置 |
| 二期 | 微信（OpenClaw 独立部署 + 薄桥接） | 与 QQ 同账本 | M4 后另立计划 |

## 15. 未决项与需要用户提供

| # | 事项 | 阻塞范围 |
| --- | --- | --- |
| ~~1~~ | ~~仓库远端确认~~ **已确认：GitHub**（origin `github.com/TeemoSun/tallybook`） | — |
| 2 | QQ 沙箱机器人 AppID/Secret（拿到后直接在设置页录入即可） | M3 真机联调（建议近两天注册，可能有审核等待） |
| 3 | 确认反向代理的认证方式和路由规则 | M4 部署 |
| 4 | 部署主机持久化路径（确认在快照策略覆盖范围内）与对外访问方式 | M4 |

## 16. 风险

| 风险 | 应对 |
| --- | --- |
| 应用无第二道认证，反代误配即全暴露 | 部署核对清单含"外网直连 8080 必须不可达"检查；`Sec-Fetch-Site` 校验兜底 CSRF |
| settings 明文存密钥 | 部署主机数据目录与快照访问权限管控；二期可选 env 主密钥加密 |
| 仅靠主机快照容灾，快照间隔内数据可能丢失 | 用户已确认接受（D9）；二期可加手动 backup 按钮 |
| 微信 iLink 服务变更/版本门槛 | channel_version 可配置并跟随官方插件；-14/401 明确降级为"需重扫"状态；解析与网页记账不受渠道故障影响 |
| 被动回复 60 分钟窗口 | 重试总窗 55min，超窗 `dropped_window` 网页可见 |
| 模型输出不稳定 | 后端不信模型金额/日期/方向；校验失败整批 pending；设置页可即时换模型/强度 |
| 构建资源有限 | 低并行构建；镜像最后构建一次 |
| 依赖拉取超时 | 使用本机配置的代理（单次命令级，不入仓库配置） |
