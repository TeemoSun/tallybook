# AGENTS.md — TallyBook

面向 AI 编码代理与人类贡献者的项目工作指南。改代码前先读完本文件；更完整的产品与设计背景见 `PRODUCT.md` 与 `DESIGN.md`。

## 项目是什么

自托管**微信聊天记账系统**：手机微信给个人号 Bot（官方 iLink/ClawBot 通道）发一句自然语言入账，网页管理流水/月度概览/设置。单人单账本、仅 CNY。

- **当前里程碑**：M0–M3 已完成并真机验收（微信发一句话入账回编号）；CI/CD 已完成（push main 自动构建并发布多架构镜像到 ghcr）；M4（部署主机 部署 + 反向代理 路由）未开始。
- **实施计划**：`docs/implementation-plan.md`（v1.3）是唯一权威规格——事务边界（§5）、微信渠道协议（§7）、安全边界（§13）、解析编排（§6.1，2026-12-09 修订）都在里面，改架构前先读。
- **历史沿革**：QQ 渠道方案已废弃（v1.3，切微信 iLink），代码里不应再出现 `qq` 相关键/分支。

## 技术栈与目录

```
backend/     Go 1.27 单二进制（module github.com/TeemoSun/tallybook/backend）
  cmd/tallybook/main.go     装配入口：config→db→settings→ledger→parsing→inbox→wechat→webapi
  internal/
    db/         SQLite(WAL) 打开/编号迁移(migrations/*.sql, PRAGMA user_version)
    settings/   运行时配置（settings 表；secret 打码；Clearable 哨兵 "-"）
    ledger/     账本领域服务（流水/分类/统计/CSV）——无 HTTP/渠道依赖
    tz/         业务时区 Asia/Shanghai（tzdata 编译进二进制）
    parsing/    解析引擎：L1 确认指令/L2 本地兜底/L3 模型工具循环（parsing/llm）
    channel/wechat/  iLink 协议客户端 + 扫码绑定状态机 + 收消息连接器
    inbox/      事件落库/幂等/worker/回执队列（事务 A–D，见计划 §5）
    webapi/     管理 API（net/http Go 1.22+ 方法路由）
    web/        go:embed 前端产物（frontend 构建输出到 internal/web/dist）
frontend/    React 18 + TS strict + Vite，零 UI 库（自绘 iOS 风格控件）
deploy/      compose.yaml + compose.env.example（镜像由 CI 构建发布）
scripts/     model-probe.py（模型回归探测）
```

第三方依赖刻意极少：`modernc.org/sqlite`（无 CGO）、`skip2/go-qrcode`、`golang.org/x/crypto`。加新依赖前先问"标准库能不能做"。

## 常用命令

```bash
# 后端（Go 在 ~/.local/go，见下）
cd backend && export PATH="$HOME/.local/go/bin:$PATH"
go vet ./...            # 提交前必须干净
go test -p 1 ./...      # 全部测试；-p 1 是本机 低资源 的资源约束

# 前端
cd frontend && pnpm install && pnpm build   # 产物输出到 backend/internal/web/dist

# 一键
make check              # vet + test
make build              # 前端构建 + Go 静态编译（CGO_ENABLED=0）
make migrate-new NAME=x # 新建迁移文件模板
```

**本机环境**：Linux 开发环境——测试/构建用低并行度；Go 装在 `~/.local/go`（不要 `apt install golang`）；直连 GitHub 时好时坏，push 失败先重试 2-3 次，再试代理 `git -c http.proxy=http://192.0.2.2:8080 push`（代理只做单次命令参数，绝不写入仓库/全局配置；内网地址不走代理）。

## 不可破坏的正确性不变量（改动前必读）

1. **单写连接**：`db.Open` 设 `SetMaxOpenConns(1)` 是正确性承重墙——seq/draft_no 用事务内 `MAX+1` 分配依赖它串行化；**任何事务持有期间不得再对同一 `*sql.DB` 发起查询**（会永久死锁，`inbox` 的 void 分支曾有此 bug，回归测试 `TestWorkerVoidNoDeadlock` 看门）。要读并发就开独立只读 DSN，绝不调大这个数。
2. **事务边界**（计划 §5）：入站事件先 `INSERT OR IGNORE` 幂等落库（事务A）→ worker 认领带 `AND status='received'` 守卫（事务B）→ 流水+事件done+回执入队**单短事务**原子提交（事务C）→ 模型调用与微信发送一律在事务外。事务C 内任何失败必须 Rollback + `retryOrFail`，吞错=回执永久丢失。
3. **零误写**：模型（L3）只提供 `amount_evidence` 原文子串，后端必须复核"是原文子串且本地可解析"才入账（整串不可解析时允许在证据片段内提取金额 token 再解析，token 仍是原文子串）；金额/方向/日期本地锚定，模型调用失败降级 L2 本地解析，本地也无法解析才转待确认（clarify），绝不猜。
4. **secret 语义**：settings 的 secret 键 GET 打码（`***`+末4位）、PUT 空串=保持不变、`"-"`=显式清除（仅 Clearable 键）。新增配置键一律进 `settings.Specs`，别开旁门。
5. **金额一律 int64 分**；时间戳 UTC RFC3339 存储、业务日期 `2006-01-02`（Asia/Shanghai）。
6. **认证边界在反代**：应用自身无登录；webapi 的 CSRF 守卫（`Sec-Fetch-Site`）对所有写方法生效，新增路由自动被覆盖，不要绕过。

## 编码约定

- **Go**：标准库优先；错误用 `%w` 包装、领域哨兵错误（`ledger.ErrNotFound` 等）配 `errors.Is` 判定；DB 方法带 `Context`；新增魔法数（退避秒数/超时）提成命名常量；日志只含事件编号/状态/耗时，**绝不打印 token/api_key/业务正文**。
- **迁移**：只增不改——新迁移文件 `migrations/NNNN_*.sql` 顺序执行；改了迁移要同步 `db_test.go` 的 user_version 断言与种子计数；**动了分类种子**（增删改名）必须同步 `parsing.canonicalCategory` 白名单与提示词里的分类清单，否则模型给的分类落不进库。
- **go:embed 顺序**：`web.go` embed `all:dist`，目录为空则编译失败——任何环境（CI/干净检出）都必须先跑 `pnpm build` 再 vet/test；`dist/.gitkeep` 已入库保底。
- **前端**：零运行时依赖（无 react-query/ui 库）；异步请求必须带 stale 防护（慢响应不得覆盖新状态）与终态出口（轮询必须有停止条件）；`tokens.css` 的语义变量是唯一颜色来源，彩色小字用 `--blue-text/--red-text/--green-text` 变体（≥4.5:1）；触控目标 ≥44px；类型与后端 JSON 契约逐字段对齐（`types.ts`）。
- **注释/错误文案**：面向用户的中文字符串（回执、校验错误）用中文；提交信息中文、一行说清"做什么+为什么"。
- **文案**：回执格式由 `inbox.composeRecordReply` 统一产出（编号+事项+金额+分类），别在调用点手拼。

## 测试约定

- 领域逻辑用表驱动测试（`ledger`/`parsing` 是范例）；渠道协议用 `httptest` 桩（`channel/wechat/bind_test.go` 是范例，能编排状态序列）。
- inbox 的测试直接驱动 `processOne`/`drainReplies`（同步、无 sleep 竞态）。
- 修 bug 必须附回归测试（先例：`TestWorkerVoidNoDeadlock`）。
- 解析用例/提示词/编排改动必须跑真模型回归：`TALLY_BASE_URL/TALLY_API_KEY`（可选 `TALLY_MODEL`）环境变量下 `go test -run TestRealModelRegression -v ./internal/parsing/`（`realmodel_test.go`，含截图真实消息回归；无环境变量自动跳过，CI 不跑真模型）。`scripts/model-probe.py` 保留作提示词变体对比工具。

## 工作流

1. 逐项交付：完成一个独立可验证的事项就 commit + push（不要攒大包）；遇到需要用户操作的阻塞点（扫码/审批/部署）就停下来问。
2. push 目标 `origin main`（GitHub `TeemoSun/tallybook`）。
3. 改 UI 前读 `DESIGN.md`（设计系统契约）；改行为前对照 `docs/implementation-plan.md`，计划与实现出现偏差时更新计划文档。
4. 不要提交：`node_modules/`、`frontend/dist/`、`*.db*`、`.env`、`backend/internal/web/dist/*`（`.gitkeep` 除外）、`.impeccable/review|mocks/`（见 `.gitignore`）。

## 已知边界（不要在 issue/注释里重复"发现"）

- 草稿补全、failed 重放、保留期清理、CSRF、热重建连接器等均已实现；QQ 残留已清。
- CI/CD：`.github/workflows/docker-publish.yml` 在 push main / 打 tag 时跑 vet+test+前端构建 → amd64 冒烟（含 CSRF 403 断言、UID 1000 数据卷写）→ 发布多架构镜像到 `ghcr.io/teemosun/tallybook`（latest/日期/semver/sha 标签）。镜像构建细节见根 `Dockerfile`（pnpm → CGO=0 静态编译 → distroless nonroot）。
- 部署：`deploy/compose.yaml`（数据卷 ./data 须在 部署主机 快照覆盖范围；端口只绑回环/内网，认证交给 反向代理）。M4 剩余事项=在 部署主机 上拉镜像起 compose + 反向代理 路由配置。
- `parsing` 编排（2026-12-09 三次修订：工具化编排）：**所有消息一律先过 L3（带只读查询工具循环），模型裁决是终审**。意图集 record/query/void/edit/clarify/out_of_scope（plan/refund_or_transfer/reply 已删：plan 归 out_of_scope；转账/还款/退款按收支+独立分类入账；澄清在聊天内闭环——追问落 pending_drafts，下一条消息带草稿上下文重裁决）。**写操作安全模型**：record（原文证据）事务C 直接入账；computed 算账/void/edit 一律落 `pending_ops` 待确认，用户回「确认/取消」（L1 本地直判）后事务外执行，claim 守卫防重复，30 分钟过期。L1 本地直判只剩 `撤销 #N`（也走确认）与 `确认/取消`。本地启发式只是模型不可用时的兜底。改编排或提示词时同步更新计划 §6.1 与 `realmodel_test.go` 用例集（跑法：`TALLY_BASE_URL/TALLY_API_KEY` 环境变量下 `go test -run TestRealModelRegression`）。
