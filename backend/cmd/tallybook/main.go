// Command tallybook 是自托管聊天记账系统的单进程入口：
// 管理 API、微信渠道适配与后台 worker 同进程运行。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/channel/wechat"
	"github.com/TeemoSun/tallybook/backend/internal/config"
	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/inbox"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/webapi"
)

// orDefaultStr 空值返回默认。
func orDefaultStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func main() {
	// 容器 healthcheck 模式：distroless 无 shell/curl，用自身二进制探测。
	healthcheckURL := flag.String("healthcheck", "", "探测给定 URL 后按退出码报告健康（容器 HEALTHCHECK 用）")
	flag.Parse()
	if *healthcheckURL != "" {
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get(*healthcheckURL)
		if err != nil {
			log.Fatalf("healthcheck: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			log.Fatalf("healthcheck: HTTP %d", resp.StatusCode)
		}
		return
	}
	if err := run(); err != nil {
		log.Fatalf("tallybook: %v", err)
	}
}

func run() error {
	log.SetFlags(log.LstdFlags | log.LUTC)

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}

	database, err := db.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	store, err := settings.New(database)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	// 首次启动种子值：只在对应键无值时写入，之后以设置页为准。
	if err := store.Seed(map[string]string{
		"llm.base_url": cfg.LLMBaseURL,
		"llm.api_key":  cfg.LLMAPIKey,
		"llm.model":    cfg.LLMModel,
		"llm.effort":   cfg.LLMEffort,
	}); err != nil {
		return fmt.Errorf("seed settings: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 网页与渠道共用同一账本服务。
	ledgerSvc := ledger.New(database)

	// 模型客户端：启动时从 settings 构建，设置保存后热替换。
	webapi.ReplaceClient(webapi.BuildClientFromSettings(store.Get))

	// 解析管线。
	pipeline := &parsing.Pipeline{
		Ledger:    ledgerSvc,
		ClientFor: webapi.ClientFor,
	}

	// 微信渠道：settings 有 bot_token 时自动恢复连接。
	inboxStore := inbox.NewStore(database, store, pipeline, ledgerSvc)
	if err := inboxStore.RecoverStartup(); err != nil {
		return fmt.Errorf("startup recover: %w", err)
	}
	// 澄清闭环：pipeline 读取 open 草稿上下文（原文+追问）拼进模型输入。
	pipeline.OpenDraft = inboxStore.OpenDraftContext

	// deps 先建：连接器通过带锁 holder 注入，换绑/回执两侧并发安全。
	// 连接器变量一律经 deps.GetConn/SetConn 存取（带锁）——裸局部变量会被
	// 绑定回调 goroutine 与主 goroutine 并发读写（-race 报数据竞争）。
	deps := &webapi.WechatDeps{Manager: nil, Store: inboxStore, Settings: store}
	webapi.SetWechatDeps(deps)

	if tok := store.Get("wechat.bot_token"); tok != "" {
		conn := wechat.NewConnector(tok, store.Get("wechat.baseurl"), store.Get("wechat.channel_version"),
			func(ev wechat.InboundEvent) {
				// 事务A：落库幂等；worker 异步处理
				ok, err := inboxStore.Ingest(ctx, inbox.Inbound{
					Channel:        ev.Channel,
					BotID:          ev.BotID,
					ConversationID: ev.ConversationID,
					MessageID:      ev.MessageID,
					SenderOpenID:   ev.SenderOpenID,
					SentAt:         ev.SentAt,
					ReceivedAt:     ev.ReceivedAt,
					Text:           ev.Text,
					ContextToken:   ev.ContextToken,
				})
				if err != nil {
					log.Printf("ingest: %v", err)
					return
				}
				_ = ok // 重复事件静默丢弃
			})
		conn.SetBotID(store.Get("wechat.ilink_bot_id"))
		conn.Start(ctx)
		deps.SetConn(conn)
	}

	bindMgr := &wechat.Manager{
		OnConfirmed: func(bctx context.Context, res wechat.QRStatus) error {
			// 保存凭证 + 启动连接
			if err := store.Update(map[string]string{
				"wechat.bot_token":     res.BotToken,
				"wechat.baseurl":       orDefaultStr(res.BaseURL, wechat.DefaultBaseURL),
				"wechat.ilink_bot_id":  res.BotID,
				"wechat.ilink_user_id": res.UserID,
			}); err != nil {
				return err
			}
			// 旧连接器停掉（带锁读取；换绑并发由 Manager 单会话 + SetConn 锁保证）
			if c := deps.GetConn(); c != nil {
				c.Stop()
			}
			// 注意：连接器必须用应用级 ctx——绑定会话的 ctx 在会话结束即取消，
			// 会把刚启动的收消息循环一起杀掉。
			conn := wechat.NewConnector(res.BotToken, res.BaseURL, store.Get("wechat.channel_version"),
				func(ev wechat.InboundEvent) {
					_, _ = inboxStore.Ingest(ctx, inbox.Inbound{
						Channel: ev.Channel, BotID: res.BotID,
						ConversationID: ev.ConversationID, MessageID: ev.MessageID,
						SenderOpenID: ev.SenderOpenID, SentAt: ev.SentAt,
						ReceivedAt: ev.ReceivedAt, Text: ev.Text,
						ContextToken: ev.ContextToken,
					})
				})
			conn.SetBotID(res.BotID)
			conn.Start(ctx)
			// 原子替换连接器（旧连接器已 Stop 并等待退出）
			deps.SetConn(conn)
			return nil
		},
		NewClient: func(baseURL, token, cv string) *wechat.Client {
			return wechat.New(baseURL, token, cv)
		},
	}
	deps.Manager = bindMgr

	// 微信配置热重建：token/baseurl/channel_version 变化时按 settings 重建并替换连接器。
	deps.SetConnRebuildHook(func() {
		tok := store.Get("wechat.bot_token")
		if tok == "" {
			if c := deps.GetConn(); c != nil {
				c.Stop()
			}
			deps.SetConn(nil)
			return
		}
		if c := deps.GetConn(); c != nil {
			c.Stop()
		}
		nc := wechat.NewConnector(tok, store.Get("wechat.baseurl"), store.Get("wechat.channel_version"),
			func(ev wechat.InboundEvent) {
				_, _ = inboxStore.Ingest(ctx, inbox.Inbound{
					Channel: ev.Channel, BotID: store.Get("wechat.ilink_bot_id"),
					ConversationID: ev.ConversationID, MessageID: ev.MessageID,
					SenderOpenID: ev.SenderOpenID, SentAt: ev.SentAt,
					ReceivedAt: ev.ReceivedAt, Text: ev.Text,
					ContextToken: ev.ContextToken,
				})
			})
		nc.SetBotID(store.Get("wechat.ilink_bot_id"))
		nc.Start(ctx)
		deps.SetConn(nc)
	})

	// 回执发送函数（经当前连接器，带锁读取）。
	// 渠道失效返回 ErrSessionLost：回执 worker 冻结队列（不计 attempts），恢复后自动续跑。
	inboxStore.SendReply = func(sctx context.Context, toUser, ctxToken, text string) error {
		c := deps.GetConn()
		if c == nil || c.NeedRescan() {
			return inbox.ErrSessionLost
		}
		return c.Send(sctx, toUser, ctxToken, text)
	}

	// 后台 worker。
	go inboxStore.RunWorker(ctx)
	go inboxStore.RunReplyWorker(ctx)
	go inboxStore.RunPendingOpSweep(ctx)
	go inboxStore.RunRetentionSweep(ctx)

	mux := webapi.NewRouter(store, ledgerSvc)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("tallybook listening on %s (data dir %s)", cfg.ListenAddr, cfg.DataDir)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Printf("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}
