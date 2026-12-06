# TallyBook 自托管聊天记账系统 — 实施计划

版本：v1.0（2026-12-06）
状态：待 review，确认后动工
上游文档：`自托管聊天记账系统 · 首版实施方案（Go）`（会话 2026-12-06）

---

## 1. 已确认决策（本轮 review 结论）

| # | 决策项 | 结论 | 备注 |
| --- | --- | --- | --- |
| D1 | QQ 收消息开发路径 | **WebSocket Gateway 先行**，Webhook 验签器作为同接口第二实现备用 | 出站连接，本测试服务器即可联调；部署主机 网络验证结果出来后可切换 |
| D2 | 解析用云端模型 | **待定**，用户稍后指定 | 接口按 OpenAI 兼容 `/chat/completions` + `response_format=json_object` 抽象，模型名/密钥/base_url 全部走配置。M1/M2 不依赖此项 |
| D3 | 部署目标 | **部署主机x86_64**，开发环境（Linux 开发环境）开发 | 镜像按 amd64 构建；复用 反向代理 HTTPS 同域反代 |
| D4 | 本轮交付物 | **仅本计划文档**，review 通过后另行确认动工 | — |

### 1.1 上游方案核实修正

| 原方案表述 | 核实结果 | 处理 |
| --- | --- | --- |
| `deepseek-flash` 非思考模式 | DeepSeek 官方模型名为 `deepseek-chat` / `deepseek-reasoner`，无 `deepseek-flash` | 已作废，等用户指定模型（D2） |
| WS / Webhook 二选一待定 | 官方文档确认管理端可随时切换两种方式；社区反映 WS 维护在弱化 | 维持"WS 先行 + Webhook 备用"，阶段一真机验证不可省 |
| 被动回复时效 | 单聊回复带原 msg_id 有效期 60 分钟、每条消息最多回复 4 次 | 回执重试总窗口收敛到 55 分钟内，超窗置 `dropped_window`，不再无限重试 |
| JSON Output | `response_format={"type":"json_object"}` 官方支持 | 解析层按此设计，但模型可换（D2），接口做兼容层 |

参考：[事件订阅与通知](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/interface-framework/event-emit.html) · [Webhook 方式](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/webhook.html) · [发送单聊消息](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages.post.html) · [botgo SDK](https://github.com/tencent-connect/botgo) · [DeepSeek JSON Output](https://api-docs.deepseek.com/zh-cn/guides/json_mode) · [DeepSeek 价格](https://api-docs.deepseek.com/zh-cn/quick_start/pricing)

---

## 2. 总体架构

```mermaid
flowchart TD
    QQ["手机 QQ 私聊"] -->|WS Gateway 出站连接| Channel["channel: 渠道适配\nqqbot(WS) / qqbot-webhook(备)"]
    Channel --> Inbox["inbox: 事件持久化与去重\n[事务A] INSERT OR IGNORE"]
    Inbox --> Worker["inbox: 单后台 worker\n[事务B] received→processing"]
    Worker --> Parse["parsing: 解析编排\n本地意图层 → 本地金额/日期层 → 云端模型(事务外)"]
    Parse --> Ledger["ledger: 账本服务\n网页与渠道共用同一套校验"]
    Parse -->|提交流水+状态+回执| Commit["[事务C] 单短事务原子提交"]
    Commit --> Reply["outbound_replies 回执队列\nworker [事务D] QQ发送(事务外)"]
    Reply --> Channel
    Web["网页(React, go:embed)"] --> API["webapi: 管理 API"]
    API --> Ledger
    Ledger --> DB[("SQLite WAL\nmodernc.org/sqlite")]
    Backup["每日 backup API 快照"] --> DB
```

单进程单二进制：`webapi` + `channel` + `inbox worker` + `backup` 同进程运行；所有并发共享一个 `*sql.DB`（WAL 模式，`busy_timeout` 5s），渠道侧与账本侧互不阻塞。

---

## 3. 仓库结构与工程约定

```
tallybook/
├── backend/
│   ├── cmd/tallybook/main.go          # 入口：装配 config→db→ledger→parsing→inbox→webapi
│   └── internal/
│       ├── config/                    # 环境变量解析与校验（§10）
│       ├── db/                        # 打开/WAL/迁移/快照
│       │   ├── db.go                  # Open: WAL, busy_timeout, foreign_keys=ON
│       │   ├── migrate.go             # 编号 SQL 迁移 + user_version 记录
│       │   ├── backup.go              # SQLite Online Backup API 快照 + 保留清理
│       │   └── migrations/0001_init.sql …
│       ├── ledger/                    # 账本领域服务（无 HTTP/渠道依赖）
│       │   ├── transaction.go         # 创建/修改/撤销/查询/月统计
│       │   ├── category.go
│       │   ├── csv.go                 # UTF-8 BOM CSV 导出
│       │   └── errors.go              # 领域错误（校验失败/不存在/已撤销）
│       ├── parsing/                   # 解析编排（§6）
│       │   ├── pipeline.go            # 三层漏斗调度
│       │   ├── intent.go              # 查询/撤销/草稿回复识别
│       │   ├── amount.go              # 中文数字/小数/元角分/总价歧义
│       │   ├── dateexpr.go            # 相对日期（sent_at 锚定 Asia/Shanghai）
│       │   ├── llm/                   # 模型客户端（OpenAI 兼容抽象，D2 可插拔）
│       │   │   ├── client.go          # 带超时 http.Client + 重试
│       │   │   └── schema.go          # 请求/响应 Go 结构体 + 校验
│       │   └── pipeline_test.go       # 表驱动测试（全部示例+边界）
│       ├── channel/                   # 渠道抽象与适配器
│       │   ├── channel.go             # InboundEvent / Replier / Connector 接口
│       │   └── qqbot/
│       │       ├── ws.go              # botgo WebSocket 接入（D1 主路径）
│       │       ├── api.go             # REST 发送（带 msg_id 被动回复）
│       │       ├── webhook.go         # ed25519 验签 http.Handler（备用，M3 后半实现）
│       │       └── bind.go            # 绑定码流程
│       ├── inbox/                     # 事件持久化、幂等、worker、回执队列
│       │   ├── inbox.go               # [事务A/B/C] 落库与状态流转
│       │   ├── worker.go              # 单 goroutine 消费 + 启动恢复
│       │   └── reply_worker.go        # 回执重试（退避+55min 窗口）
│       ├── webapi/                    # 管理 API（Go 1.22+ http.ServeMux 方法路由）
│       │   ├── router.go  auth.go  tx_handlers.go  stats_handlers.go
│       │   ├── settings_handlers.go  parse_try.go    # 解析试金石
│       │   └── middleware.go          # session 校验 / JSON 编码 / 日志
│       ├── auth/                      # 密码哈希(bcrypt) + cookie session
│       └── web/web.go                 # go:embed 前端产物 + SPA fallback
├── frontend/                          # React + TS + Vite + Semi Design
│   └── src/pages/{transactions,overview,settings}/
├── deploy/
│   ├── Dockerfile                     # 多阶段（§11）
│   ├── compose.yaml
│   └── backup-verify.sh               # 快照恢复校验脚本
├── docs/                              # 本文档、验收记录
└── Makefile                           # 见下
```

Makefile 目标：`make migrate-new NAME=xxx`（迁移模板）、`make test`、`make build`（前端+Go）、`make image`（Docker amd64）、`make run`、`make check`（vet+test+前端 build）。

**环境准备（M0）**：开发环境 无 Go 工具链，将官方 tarball 安装到 `~/.local/go`（免 sudo，不污染系统）；Go 与前端测试在开发环境 单进程低并行度运行（低资源 资源限制）；Docker 仅用于产物镜像构建，不做大体积多架构构建。

**代码约定**：Go 标准库优先（`net/http`/`encoding/json`/`database/sql`），第三方仅 `modernc.org/sqlite`、`golang.org/x/crypto/bcrypt`、QQ `botgo`（M3 引入）；所有时间戳 UTC 存储，业务日期为 Asia/Shanghai 本地日期字符串 `2006-01-02`；金额一律 `int64` 分。

---

## 4. 数据模型（迁移 0001 全量 DDL 草案）

```sql
-- 流水
CREATE TABLE transactions (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  seq           INTEGER NOT NULL UNIQUE,        -- 用户可见编号 #128
  ledger_id     INTEGER NOT NULL DEFAULT 1,     -- 首版单账本，字段预留
  direction     TEXT NOT NULL CHECK (direction IN ('income','expense')),
  amount_cents  INTEGER NOT NULL CHECK (amount_cents > 0 AND amount_cents <= 9999999),
  currency      TEXT NOT NULL DEFAULT 'CNY',
  category_id   INTEGER REFERENCES categories(id),   -- NULL = 待分类
  payment_method TEXT,                          -- 可空标签
  note          TEXT,
  txn_date      TEXT NOT NULL,                  -- '2026-12-06' 本地交易日
  txn_time      TEXT,                           -- 可空 'HH:MM'，未知则 NULL
  source        TEXT NOT NULL DEFAULT 'manual', -- manual | qq | web_parse_draft
  batch_id      TEXT,                           -- 同消息多笔共享
  batch_index   INTEGER,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','void')),
  voided_at     TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE INDEX idx_tx_date   ON transactions(txn_date, status);
CREATE INDEX idx_tx_batch  ON transactions(batch_id);

-- 分类
CREATE TABLE categories (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  direction TEXT NOT NULL CHECK (direction IN ('income','expense')),
  name TEXT NOT NULL, sort INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  UNIQUE(direction, name)
);
-- 预置：支出[餐饮 交通 购物 居住 娱乐 医疗 日用 其他 待分类] 收入[工资 其他]

-- 渠道身份
CREATE TABLE channel_identities (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel TEXT NOT NULL, bot_id TEXT NOT NULL, sender_openid TEXT NOT NULL,
  bind_code TEXT,                                -- 一次性绑定码，用后清空
  bound_at TEXT, enabled INTEGER NOT NULL DEFAULT 1,
  ledger_id INTEGER NOT NULL DEFAULT 1,
  UNIQUE(channel, bot_id, sender_openid)
);

-- 入站事件（幂等键 = 渠道+机器人+会话+消息ID）
CREATE TABLE inbound_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel TEXT NOT NULL, bot_id TEXT NOT NULL,
  conversation_id TEXT NOT NULL, message_id TEXT NOT NULL,
  sender_openid TEXT NOT NULL,
  sent_at TEXT,                                  -- 平台时间，缺省 NULL
  received_at TEXT NOT NULL,                     -- 服务接收时刻（回退锚点）
  status TEXT NOT NULL DEFAULT 'received'
      CHECK (status IN ('received','processing','done','failed')),
  raw_text TEXT,                                 -- 短期保留（§10 保留期）
  fail_reason TEXT, retries INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  UNIQUE(channel, bot_id, conversation_id, message_id)
);
CREATE INDEX idx_ev_status ON inbound_events(status, received_at);

-- 待确认草稿（独立编号，排除在统计外）
CREATE TABLE pending_drafts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  draft_no INTEGER NOT NULL UNIQUE,              -- #D12
  ledger_id INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),
  payload TEXT NOT NULL,                         -- JSON：条目+缺失字段+澄清问题
  status TEXT NOT NULL DEFAULT 'open'
      CHECK (status IN ('open','resolved','cancelled')),
  reply_status TEXT NOT NULL DEFAULT 'pending',  -- 关联回执状态
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);

-- 回执队列
CREATE TABLE outbound_replies (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ledger_id INTEGER NOT NULL DEFAULT 1,
  inbound_event_id INTEGER REFERENCES inbound_events(id),  -- 携带原 msg_id 被动回复
  draft_id INTEGER REFERENCES pending_drafts(id),
  content TEXT NOT NULL,                         -- 纯文本
  status TEXT NOT NULL DEFAULT 'queued'
      CHECK (status IN ('queued','sent','failed','dropped_window')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_retry_at TEXT, last_error TEXT,
  created_at TEXT NOT NULL, sent_at TEXT
);
CREATE INDEX idx_rp_status ON outbound_replies(status, next_retry_at);

-- 管理会话 / 设置
CREATE TABLE sessions (token_hash TEXT PRIMARY KEY, expires_at TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);  -- 密码哈希/绑定码形态配置等
```

迁移机制：`db/migrations/NNNN_*.sql` 顺序执行，`PRAGMA user_version` 记录当前版本，启动时自动升级；迁移在启动事务内执行失败即拒绝启动。

---

## 5. 核心流程与事务边界

### 5.1 入站事件 → 入账 → 回执

```
QQ WS 收到 C2C_MESSAGE_CREATE
 └─[事务A] INSERT OR IGNORE inbound_events(...)，status='received'
     └─ 幂等键冲突 → 直接丢弃（平台重推场景）；同 channel 会话连发两条同文 → message_id 不同 → 各自成事件
 inbox worker（单 goroutine）
 └─[事务B] 取最旧 received → 置 processing（防重启重复消费）
     ├─ 身份未绑定 → 生成一次性绑定码，回执"绑定指引"，事件置 done，结束
     ├─ 本地意图命中（查询/撤销/草稿回复）→ 调 ledger/parsing，事务外
     ├─ 其余 → 调模型（事务外，超时 15s，重试 ≤2）
     └─[事务C] 单个短事务原子提交：
          transactions / pending_drafts 写入（seq、draft_no 在此分配）
          + inbound_events.status='done'
          + outbound_replies 入队
        若解析失败可恢复失败 → 事件回 'received' 并 retries+1，≥3 次置 failed（网页可见，可手记）
 回执 worker
 └─[事务D] 取 queued 且 next_retry_at 到期 → 事务外调 QQ REST 发送（带原 msg_id）
     ├─ 成功 → status='sent'
     ├─ 失败 → attempts+1，指数退避 5s/30s/5m/30m，attempts≥4 或距创建 >55min → dropped_window
```

### 5.2 重启恢复

启动序列：跑迁移 → 将遗留 `processing` 事件复位 `received` → `queued` 回执按 next_retry_at 继续重试 → 启动 WS 连接 → 起各 worker。事务 C 保证不存在"半笔"：流水与状态与回执同生共死。

### 5.3 seq / draft_no 分配

同一事务 C 内 `SELECT COALESCE(MAX(seq),0)+1 FROM transactions`；竞争由 SQLite 写锁串行化保证。撤销/草稿不影响已分配编号；已提交流水回执失败后重发沿用原编号（编号在事务 C 已固化）。

---

## 6. 解析引擎（三层漏斗，目标"零误写"）

### 6.1 层级

| 层 | 职责 | 失败处理 |
| --- | --- | --- |
| L1 本地意图（确定性，无模型） | `本月花了多少`/`这个月收入` 类查询；`撤销 #N`；草稿回复（纯数字 / `#D12 32`）；纯金额补充 | 不命中 → L2 |
| L2 本地金额与日期 | 中文数字（两/廿/块/毛…）+ 小数 + 元角分；`一共` 合并检测；`两瓶…3元` 总价歧义检测；相对日期（昨天/前天/上周三/3号/12月1日）以 `sent_at` 锚定 | 歧义未决 → 直接 pending_draft，不进 L3 |
| L3 云端模型（OpenAI 兼容，D2 可插拔） | 输出结构化意图/条目/证据/澄清问题 | 超时/空/坏 JSON 重试 ≤2，仍失败 → pending + 网页手记入口 |

### 6.2 模型响应契约（`response_format=json_object`）

```json
{
  "intent": "record | plan | refund_or_transfer | out_of_scope",
  "items": [{
    "amount_evidence": "28.5",       // 必须是原文子串，后端重新解析，不信模型算术
    "direction_hint": "expense|income|unknown",
    "category_hint": "餐饮",
    "payment_hint": "支付宝",
    "time_expression": "昨天",
    "note": "午饭"
  }],
  "total_group": {"evidence": "一共35", "item_notes": ["午饭","咖啡"]},
  "clarify": "3 元是总价，还是每瓶 3 元？",
  "scope_note": "转账/还款不计入支出"
}
```

后端校验（任一不过 → 整批 pending，含已明确条目，防重复添加）：
1. `amount_evidence` 在原文中存在且可被 L2 解析器解析出正分数；模型不得自行加减金额。
2. `direction`、`txn_date`（本地锚定）、分类必须能落在应用内分类表（否则归"待分类"）。
3. `intent=plan` → 回复"当前没有入账"；`refund_or_transfer` → 不入账，回复引导网页核对；`out_of_scope` → 回复本期范围提示。
4. 字段类型/枚举不合法 → 视为无效响应走重试。

### 6.3 测试用例集（表驱动，进 CI）

上游文档 §3 全部 11 例 + 补充边界：`0 元`、`100000 元`（超上限触发确认）、`花了三十四块五毛`、`12月3号打车 20`、`上周五吃饭 55`、`转给他 500`（范围提示）、`还信用卡 2000`（范围提示）、空文本、纯 emoji、模型返回坏 JSON/超时桩。验收标准：**歧义用例零误写**（宁可 pending 不错记）。

---

## 7. QQ 渠道设计

### 7.1 接口抽象（微信二期只加适配器）

```go
type InboundEvent struct {
    Channel, BotID, ConversationID, MessageID, SenderOpenID string
    SentAt    *time.Time   // 平台时间，可空
    ReceivedAt time.Time   // 服务接收时刻
    Text      string
}
type Connector interface { Start(ctx) error; Healthy() bool; LastEventAt() *time.Time }
type Replier interface { Reply(ctx, InboundEvent, text string) error }  // 携带原 msg_id 被动回复
```

### 7.2 WebSocket 主路径（D1）

- `botgo` WS 接入，intents 订阅 `C2C_MESSAGE_CREATE`；断线指数退避重连（1s→60s 封顶），重启后会话重建。
- 凭证：`QQ_APP_ID` / `QQ_APP_SECRET` 仅环境配置；出口 IP 白名单在后台按需配置（阶段一验证项）。
- 收到事件立即过 [事务A] 落库再处理，WS 回调内不做业务。

### 7.3 绑定流程

首次私聊未绑定 openid → 不记账，回复 6 位一次性绑定码（网页设置页生成，10 分钟有效）→ 用户在网页输入 openid 对应码完成绑定 → 后续按 `channel_identities` 放行。绑定码单次有效、用后即清。

### 7.4 Webhook 备用（同接口实现）

`POST /qq/callback` 独立路由：ed25519 验签（原始 body）、URL 回显校验、验签通过即 [事务A] 落库后 200 返回。部署主机 网络验证通过后启用，代码在 M3 后半完成但默认不挂路由。

---

## 8. Web API 规格（`/api`，cookie session 鉴权）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/login` / `/api/logout` | 密码登录（bcrypt），cookie 30 天 |
| GET | `/api/transactions?month=&direction=&category=&q=&cursor=` | 分页流水 |
| POST | `/api/transactions` | 手动新增（direction/amount/category/date/time/payment/note） |
| PUT | `/api/transactions/{id}` | 修改（记录修订时间） |
| POST | `/api/transactions/{id}/void` | 撤销（软删） |
| GET | `/api/stats?month=` | 收入/支出/结余 + 分类占比 |
| GET | `/api/export.csv?month=` | UTF-8 BOM CSV |
| GET/POST/PUT | `/api/categories` | 分类维护 |
| GET | `/api/overview` | 渠道健康、最后收消息时间、待处理数、最近错误 |
| POST | `/api/bind-codes` | 生成一次性绑定码 |
| GET/POST | `/api/drafts` | 待确认草稿列表 / 直接补全入账 |
| POST | `/api/parse-try` | 解析试金石（开发期验证用例，不写库） |

网页与渠道共用 `ledger` 服务层，同一套校验（金额上限、日期格式、分类存在性、撤销幂等）。

---

## 9. 前端（React + TS + Vite + Semi Design）

三页路由（移动优先，桌面自适应）：
- **流水**：月切换、收支列表（金额方向着色、#编号、撤销入口、编辑抽屉）、筛选（方向/分类/关键字）、CSV 导出按钮。
- **月度概览**：收支结余三卡 + 分类占比条形（CSS 实现，不引图表库）、支持触控。
- **设置**：密码修改、分类管理、绑定码生成、QQ 连接状态/最后收消息/待处理数、手动补草稿、备份状态与下载。

构建产物 `go:embed` 进二进制；SPA fallback 到 `index.html`；`/api` 同域，部署时由 反向代理 统一 HTTPS。

---

## 10. 配置、密钥与保留期

| 环境变量 | 必填 | 说明 |
| --- | --- | --- |
| `DATA_DIR` | 是 | SQLite + 快照 + 凭证目录（容器内 `/data`，卷挂载） |
| `LISTEN_ADDR` | 否 | 默认 `:8080`（容器内部端口） |
| `ADMIN_PASSWORD_FILE` / `ADMIN_PASSWORD` | 是 | 首启生成或指定，bcrypt 存储 |
| `SESSION_TTL` | 否 | 默认 30d |
| `QQ_APP_ID` / `QQ_APP_SECRET` | M3 起 | QQ 凭证，仅服务端 |
| `QQ_TRANSPORT` | 否 | `ws`（默认）`webhook` |
| `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` | D2 定后 | OpenAI 兼容端点，模型待用户指定 |
| `LLM_TIMEOUT` | 否 | 默认 15s |
| `TZ_NAME` | 否 | 固定 `Asia/Shanghai`（tzdata 编译进二进制，忽略此变量） |
| `RAW_RETENTION` / `REPLY_RETENTION` / `BACKUP_KEEP` | 否 | 默认 14d / 7d / 7 份 |

运行日志只记事件编号、状态、耗时；业务正文仅存于待处理窗口与排错期（`raw_text` 14 天清理任务）。模型密钥、QQ 凭证不出现在日志与回执中。

---

## 11. 部署（部署主机 x86_64）

Dockerfile 多阶段：
1. `node:24-slim`：`pnpm install && pnpm build` 出 `frontend/dist`。
2. `golang:1.24-alpine`：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 编译静态二进制（embed 前端产物），加 `time/tzdata`。
3. `gcr.io/distroless/static-debian12:nonroot`：仅二进制，非 root 用户，目标镜像 < 30MB。

compose 单服务：volume 挂 `DATA_DIR`、`logging: max-size 10mb, max-file 3`、`user: nonroot`；健康检查 `HEALTHCHECK` 打 `/healthz`；QQ 回调（若启用）由 反向代理 独立路径发布，管理入口沿用现有访问控制。

部署后核对清单：数据目录读写（nonroot uid）、空闲内存、日志轮转生效、快照任务产出、`deploy/backup-verify.sh` 恢复校验通过、记录镜像与二进制大小。

备份：每日 03:30 SQLite Online Backup API 快照到 `DATA_DIR/backups/`，保留 7 份；恢复校验脚本定期在临时目录 restore + 完整性检查 + 行数对账。

---

## 12. 观测与健康

- `GET /healthz`：进程与 DB 可写（核心）。`GET /readyz`：含 QQ 连接状态（`Connector.Healthy()`），二者分开。
- 网页 overview 页可见：最后一次收取消息时间、WS 状态、待处理事件/草稿/回执数量、最近错误。
- QQ/模型不可用时网页记账不受影响（渠道故障不阻塞 ledger）。

---

## 13. 安全要点

- 非 root 容器；管理 API 全部走 session 中间件；`/api` 与回调路由分离。
- 验签用原始 body（先验签后解析）；回调路由独立发布，可被 CrowdSec/反代单独管控。
- SQL 全部参数化；回执内容纯文本转义；CSV 导出需登录。
- 密钥仅环境变量注入；日志脱敏（不落 openid 全文、不落业务正文）。

---

## 14. 里程碑与验收

| 阶段 | 内容 | 完成条件 | 前置 |
| --- | --- | --- | --- |
| M0（0.5d） | Go 环境、仓库骨架、迁移框架、Makefile | `make check` 绿；迁移 0001 可升降级 | D3 已确认 |
| M1（2-3d） | 基础账本 + API + 三页网页 + 备份 | 手机新增/编辑/撤销；统计与导出金额一致；快照可恢复；记录镜像大小 | 无 |
| M2（2-3d） | 解析引擎 + 全量表驱动测试 + 试金石页 | 覆盖 §6.3 全部用例；歧义零误写；模型客户端可配置（D2 到位后插入实测） | 无 |
| M3（1-2d） | QQ 闭环：WS 接入、绑定、队列、回执、恢复 | 真机一句入账回编号；网页同笔可查；同事件重放只记一次；同文两条各记一笔；重启恢复 | 用户完成沙箱机器人注册 |
| M3.5 | Webhook 验签器实现（默认不挂路由） | 代码 + 单测通过，部署主机 网络验证后可切换 | — |
| M4 | 部署主机 部署 + 验收记录 | compose 起服务；部署核对清单全过 | M1-M3 |
| 二期 | 微信（OpenClaw 独立部署 + 薄桥接） | 与 QQ 同账本 | M4 后另立计划 |

## 15. 未决项与需要用户提供

| # | 事项 | 阻塞范围 |
| --- | --- | --- |
| 1 | 解析模型指定（D2）：模型名、API key、base_url | 仅 M2 后半实测与上线；M1/M2 规则层不受阻 |
| 2 | QQ 沙箱机器人：AppID/Secret、后台单聊权限与 WS 开关、出口 IP 白名单确认 | M3 真机联调 |
| 3 | 部署主机 现状：反向代理 HTTPS 域名/证书、对外访问方式、可用持久化路径 | M4 部署形态（WS 路径不受阻） |
| 4 | 管理页密码：首启生成 or 用户指定 | M1 交付时确认 |

## 16. 风险

| 风险 | 应对 |
| --- | --- |
| QQ 后台对目标机器人关闭 WS 或加出口 IP 白名单 | 阶段一真机验证；Webhook 备用实现先行备好；极端情况走"公网轻量入口暂存事件 + 部署主机 出站领取"，账本与管理页仍留 部署主机 |
| 被动回复 60 分钟窗口 | 重试总窗 55min，超窗 `dropped_window` 网页可见不丢信息 |
| 模型输出不稳定 | 后端不信模型金额/日期/方向，校验失败整批 pending，零误写优先于自动化率 |
| 开发环境 低资源 构建资源 | 测试与前端构建单进程/低并行；部署主机 镜像只在最后构建一次 |
| modernc.org/sqlite 与 botgo 依赖拉取超时 | 走 192.0.2.2:8080 代理（单次命令级，不写入仓库配置） |
