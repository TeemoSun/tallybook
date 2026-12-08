// Command tallybook 是自托管聊天记账系统的单进程入口：
// 管理 API、QQ 渠道适配与后台 worker 同进程运行。
package main

import (
	"context"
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
		"llm.base_url":  cfg.LLMBaseURL,
		"llm.api_key":   cfg.LLMAPIKey,
		"llm.model":     cfg.LLMModel,
		"llm.effort":    cfg.LLMEffort,
		"qq.app_id":     cfg.QQAppID,
		"qq.app_secret": cfg.QQAppSecret,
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
		Settings:  store,
		Ledger:    ledgerSvc,
		ClientFor: webapi.ClientFor,
	}

	// 微信渠道：settings 有 bot_token 时自动恢复连接。
	inboxStore := inbox.NewStore(database, store, pipeline, ledgerSvc)
	if err := inboxStore.RecoverStartup(); err != nil {
		log.Printf("startup recover: %v", err)
	}

	var conn *wechat.Connector
	if tok := store.Get("wechat.bot_token"); tok != "" {
		conn = wechat.NewConnector(tok, store.Get("wechat.baseurl"), store.Get("wechat.channel_version"),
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
	}

	var bindMgr *wechat.Manager
	bindMgr = &wechat.Manager{
		OnConfirmed: func(bctx context.Context, res wechat.QRStatus) error {
			// 保存凭证 + 启动连接
			if err := store.Update(map[string]string{
				"wechat.bot_token":     res.BotToken,
				"wechat.baseurl":       orDefaultStr(res.BaseURL, "https://ilinkai.weixin.qq.com"),
				"wechat.ilink_bot_id":  res.BotID,
				"wechat.ilink_user_id": res.UserID,
			}); err != nil {
				return err
			}
			if conn != nil {
				conn.Stop()
			}
			// 注意：连接器必须用应用级 ctx——绑定会话的 ctx 在会话结束即取消，
			// 会把刚启动的收消息循环一起杀掉。
			conn = wechat.NewConnector(res.BotToken, res.BaseURL, store.Get("wechat.channel_version"),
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
			// 重设连接器引用与回执发送函数
			webapi.SetWechatDeps(&webapi.WechatDeps{
				Manager: bindMgr, Conn: conn, Store: inboxStore, Settings: store,
			})
			return nil
		},
		NewClient: func(baseURL, token, cv string) *wechat.Client {
			return wechat.New(baseURL, token, cv)
		},
	}
	webapi.SetWechatDeps(&webapi.WechatDeps{
		Manager: bindMgr, Conn: conn, Store: inboxStore, Settings: store,
	})

	// 回执发送函数（经当前连接器）。
	// 渠道失效返回 ErrSessionLost：回执 worker 冻结队列（不计 attempts），恢复后自动续跑。
	inboxStore.SendReply = func(sctx context.Context, toUser, ctxToken, text string) error {
		if conn == nil {
			return inbox.ErrSessionLost
		}
		if conn.NeedRescan() {
			return inbox.ErrSessionLost
		}
		return conn.Send(sctx, toUser, ctxToken, text)
	}

	// 后台 worker。
	go inboxStore.RunWorker(ctx)
	go inboxStore.RunReplyWorker(ctx)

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
