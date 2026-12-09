package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDecodeContent(t *testing.T) {
	good := `{"intent":"record","items":[{"amount_evidence":"28.5","direction_hint":"expense","category_hint":"餐饮","payment_hint":"支付宝","time_expression":"","note":"午饭"}],"total_group":null,"clarify":null,"scope_note":null}`
	res, err := DecodeContent(good)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res.Intent != "record" || len(res.Items) != 1 || res.Items[0].AmountEvidence != "28.5" {
		t.Fatalf("res = %+v", res)
	}

	// 围栏包裹
	fenced := "```json\n" + good + "\n```"
	if _, err := DecodeContent(fenced); err != nil {
		t.Fatalf("fenced decode: %v", err)
	}

	// 空
	if _, err := DecodeContent(""); err == nil {
		t.Error("empty should fail")
	}
	// 坏 JSON
	if _, err := DecodeContent("not json"); err == nil {
		t.Error("bad json should fail")
	}
	// 非法 intent
	bad := `{"intent":"execute","items":[]}`
	if _, err := DecodeContent(bad); err == nil {
		t.Error("bad intent should fail")
	}
	// 非法 direction
	badDir := `{"intent":"record","items":[{"amount_evidence":"5","direction_hint":"up"}]}`
	if _, err := DecodeContent(badDir); err == nil {
		t.Error("bad direction should fail")
	}
}

func TestClientParseWithStub(t *testing.T) {
	var seenPath, seenAuth, seenModel, seenEffort string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAuth = r.Header.Get("Authorization")
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		seenModel = req.Model
		seenEffort = req.ReasoningEffort
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": `{"intent":"record","items":[{"amount_evidence":"329","direction_hint":"expense","category_hint":"购物","payment_hint":"","time_expression":"昨天","note":"买鞋"}],"total_group":null,"clarify":null,"scope_note":null}`,
				},
			}},
		})
	}))
	defer srv.Close()

	c := NewClient(Config{
		BaseURL: srv.URL, APIKey: "sk-test", Model: "glm-5.3-flash",
		Effort: "low", Timeout: 5 * time.Second,
	})
	res, err := c.Parse(context.Background(), "昨天买了双鞋 329", "2026-12-06 10:00", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if seenPath != "/chat/completions" {
		t.Errorf("path = %s", seenPath)
	}
	if seenAuth != "Bearer sk-test" {
		t.Errorf("auth = %s", seenAuth)
	}
	if seenModel != "glm-5.3-flash" || seenEffort != "low" {
		t.Errorf("model=%s effort=%s", seenModel, seenEffort)
	}
	if len(res.Items) != 1 || res.Items[0].TimeExpression != "昨天" {
		t.Fatalf("res = %+v", res)
	}
}

func TestClientRetriesOnBadJSON(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"let me think about it"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"intent\":\"out_of_scope\",\"items\":[]}"}}]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Effort: "off", Timeout: 5 * time.Second})
	// chatOnce 网络层重试对坏 JSON 同样生效（同一 payload 重发）
	res, err := c.Parse(context.Background(), "你好", "2026-12-06 10:00", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.Intent != "out_of_scope" {
		t.Fatalf("intent = %s", res.Intent)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

// 工具循环回归：模型先调工具（拿流水定位目标），执行器把结果喂回去，最终出裁决。
func TestClientToolLoop(t *testing.T) {
	var rounds int
	var toolArgs string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rounds++
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if rounds == 1 {
			// 第一轮：模型发起工具调用
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": "",
						"tool_calls": []map[string]any{{
							"id":   "call_1",
							"type": "function",
							"function": map[string]any{
								"name":      ToolSearchTx,
								"arguments": `{"q":"午饭"}`,
							},
						}},
					},
					"finish_reason": "tool_calls",
				}},
			})
			return
		}
		// 第二轮：确认工具结果已注入后出裁决
		var foundToolResult bool
		for _, m := range req.Messages {
			if m.Role == "tool" && strings.Contains(m.Content, `"seq":5`) {
				foundToolResult = true
			}
		}
		if !foundToolResult {
			t.Errorf("第二轮请求未注入工具结果: %+v", req.Messages)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": `{"intent":"void","seq":5,"items":[],"total_group":null,"clarify":null,"scope_note":null}`,
				},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Effort: "off", Timeout: 5 * time.Second})
	res, err := c.Parse(context.Background(), "撤销昨天的午饭", "2026-12-06 10:00",
		func(_ context.Context, name, args string) (string, error) {
			if name != ToolSearchTx {
				t.Errorf("tool = %s", name)
			}
			toolArgs = args
			return `[{"seq":5,"note":"午饭","amount":"28.50","date":"2026-12-05"}]`, nil
		})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.Intent != "void" || res.Seq != 5 {
		t.Fatalf("res = %+v", res)
	}
	if toolArgs != `{"q":"午饭"}` {
		t.Errorf("toolArgs = %s", toolArgs)
	}
	if rounds != 2 {
		t.Errorf("rounds = %d, want 2", rounds)
	}
}

// 轮数上限：模型一直调工具时，超过 MaxToolRounds 强制要求出裁决（不再给 tools）。
func TestClientToolLoopForceFinal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) > 2 && len(req.Tools) == 0 {
			// 强制终局轮：不给 tools，返回裁决
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"intent\":\"clarify\",\"clarify\":\"你到底要干嘛？\"}"}}]}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "",
					"tool_calls": []map[string]any{{
						"id":   "call_x",
						"type": "function",
						"function": map[string]any{"name": ToolListCats, "arguments": "{}"},
					}},
				},
			}},
		})
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", Effort: "off", Timeout: 5 * time.Second})
	res, err := c.Parse(context.Background(), "嗯", "2026-12-06 10:00",
		func(_ context.Context, _, _ string) (string, error) { return "[]", nil })
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.Intent != "clarify" {
		t.Fatalf("res = %+v", res)
	}
}

func TestSystemPromptIsSelfContained(t *testing.T) {
	p := SystemPrompt("2026-12-06 10:00")
	for _, want := range []string{"amount_evidence", "json_object 不需要出现", "2026-12-06", "clarify"} {
		if want == "json_object 不需要出现" {
			continue
		}
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	if strings.Contains(p, "结构同前") {
		t.Error("prompt must not reference prior context")
	}
}
