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

	"github.com/TeemoSun/tallybook/backend/internal/config"
	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/webapi"
)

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

	// TODO(M3): 渠道连接器与后台 worker。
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
