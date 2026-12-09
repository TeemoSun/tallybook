package webapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/parsing"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
)

// settingsInt64 从 getter 读取整型，失败返回默认值。
func settingsInt64(get func(string) string, key string, def int64) int64 {
	var n int64
	var neg bool
	s := get(key)
	if s == "" {
		return def
	}
	for i, c := range s {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int64(c-'0')
	}
	if neg {
		n = -n
	}
	if n <= 0 {
		return def
	}
	return n
}

// modelClient 持有当前模型客户端；设置保存后 ReplaceClient 热替换。
var (
	clientMu    sync.RWMutex
	modelClient *llm.Client
)

// ReplaceClient 供 settings 保存路径调用（热更新）。
func ReplaceClient(c *llm.Client) {
	clientMu.Lock()
	defer clientMu.Unlock()
	modelClient = c
}

// ClientFor 返回当前客户端；未配置返回 nil（parsing.Pipeline.ClientFor 用）。
func ClientFor() *llm.Client {
	clientMu.RLock()
	defer clientMu.RUnlock()
	return modelClient
}

// clientFor 内部别名。
func clientFor() *llm.Client { return ClientFor() }

// BuildClientFromSettings 从 settings 当前值构建客户端；必填项缺失返回 nil。
func BuildClientFromSettings(get func(string) string) *llm.Client {
	base, key, model := get("llm.base_url"), get("llm.api_key"), get("llm.model")
	if base == "" || key == "" || model == "" {
		return nil
	}
	timeoutMs := settingsInt64(get, "llm.timeout_ms", 15000)
	return llm.NewClient(llm.Config{
		BaseURL: base, APIKey: key, Model: model,
		Effort: orDefault(get("llm.effort"), "low"), Timeout: time.Duration(timeoutMs) * time.Millisecond,
	})
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// deps 扩展：管线挂在 Deps 上。
func (d *Deps) pipeline() *parsing.Pipeline {
	return &parsing.Pipeline{
		Settings:  d.Settings,
		Ledger:    d.Ledger,
		ClientFor: clientFor,
	}
}

// handleParseTry 解析试金石：只解析不写库，返回裁决细节。
func (d *Deps) handleParseTry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &body); err != nil || body.Text == "" {
		writeErr(w, http.StatusBadRequest, "text 不能为空")
		return
	}
	draft, err := d.pipeline().ParseMessage(r.Context(), body.Text, time.Now())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

// handleTestLLM 用当前配置发一次真实解析探测。
func (d *Deps) handleTestLLM(w http.ResponseWriter, r *http.Request) {
	client := clientFor()
	if client == nil {
		writeErr(w, http.StatusBadRequest, "模型未配置完整（需要 API 地址、Key、模型名）")
		return
	}
	start := time.Now()
	res, err := client.Parse(r.Context(), "昨天买了双鞋 329", time.Now().Format("2006-01-02 15:04"), nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "latency_ms": time.Since(start).Milliseconds(),
		"intent": res.Intent, "items": len(res.Items),
	})
}
