package settings_test

import (
	"testing"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
)

func newStore(t *testing.T) *settings.Store {
	t.Helper()
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store, err := settings.New(database)
	if err != nil {
		t.Fatalf("settings.New: %v", err)
	}
	return store
}

func TestUpdateValidatesAndPersists(t *testing.T) {
	store := newStore(t)

	if err := store.Update(map[string]string{
		"llm.base_url": "https://api.example.test/v1",
		"llm.api_key":  "sk-test1234",
		"llm.model":    "glm-5.3-flash",
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got := store.Get("llm.model"); got != "glm-5.3-flash" {
		t.Fatalf("model = %q", got)
	}

	// 打码视图：密钥只露末 4 位。
	for _, item := range store.View() {
		if item.Key == "llm.api_key" {
			if item.Value != "***1234" {
				t.Fatalf("masked api_key = %q, want ***1234", item.Value)
			}
			if item.HasValue != true {
				t.Fatal("api_key HasValue should be true")
			}
		}
	}

	// 空值 = 保持不变。
	if err := store.Update(map[string]string{"llm.api_key": ""}); err != nil {
		t.Fatalf("update empty secret: %v", err)
	}
	if got := store.Get("llm.api_key"); got != "sk-test1234" {
		t.Fatalf("api_key changed unexpectedly: %q", got)
	}

	// 非法值整体拒绝。
	if err := store.Update(map[string]string{
		"llm.model":  "x",
		"llm.effort": "ultra",
	}); err == nil {
		t.Fatal("invalid effort should be rejected")
	}
	if got := store.Get("llm.model"); got != "glm-5.3-flash" {
		t.Fatalf("model must stay unchanged after rejected batch: %q", got)
	}

	// 未知键拒绝。
	if err := store.Update(map[string]string{"nope.key": "1"}); err == nil {
		t.Fatal("unknown key should be rejected")
	}
}

func TestSeedOnlyFillsEmptyKeys(t *testing.T) {
	store := newStore(t)
	if err := store.Seed(map[string]string{
		"llm.model":  "seed-model",
		"llm.effort": "high", // 已有默认值 low，不应覆盖
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if got := store.Get("llm.model"); got != "seed-model" {
		t.Fatalf("model = %q, want seed-model", got)
	}
	if got := store.Get("llm.effort"); got != "low" {
		t.Fatalf("effort = %q, want low (seed must not override)", got)
	}

	// 再次种子不覆盖用户已改的值。
	if err := store.Update(map[string]string{"llm.model": "user-model"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := store.Seed(map[string]string{"llm.model": "seed-model"}); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	if got := store.Get("llm.model"); got != "user-model" {
		t.Fatalf("model = %q, want user-model", got)
	}
}
