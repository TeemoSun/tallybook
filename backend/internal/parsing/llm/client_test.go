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
	var seenPath, seenAuth, seenModel, seenEffort, seenFormat string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAuth = r.Header.Get("Authorization")
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		seenModel = req.Model
		seenEffort = req.ReasoningEffort
		if req.ResponseFormat != nil {
			seenFormat = req.ResponseFormat.Type
		}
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
	res, err := c.Parse(context.Background(), "昨天买了双鞋 329", "2026-12-06 10:00")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if seenPath != "/chat/completions" {
		t.Errorf("path = %s", seenPath)
	}
	if seenAuth != "Bearer sk-test" {
		t.Errorf("auth = %s", seenAuth)
	}
	if seenModel != "glm-5.3-flash" || seenEffort != "low" || seenFormat != "json_object" {
		t.Errorf("model=%s effort=%s format=%s", seenModel, seenEffort, seenFormat)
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
	res, err := c.Parse(context.Background(), "你好", "2026-12-06 10:00")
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
