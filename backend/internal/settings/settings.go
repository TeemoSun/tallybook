// Package settings 管理运行时配置（D5）：存 SQLite settings 表，
// 提供内存缓存、敏感项打码与校验。环境变量仅在对应键不存在时作种子值。
package settings

import (
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Spec 定义一个配置键的类型与校验规则。
type Spec struct {
	Key      string
	Secret   bool // GET 时打码；PUT 空值 = 保持不变
	Required bool // 是否必须有值才能生效（用于 test-llm 等前置检查）
	Validate func(string) error

	// Clearable=true 时允许传哨兵值 "-" 显式清除（解绑等必须清空的场景）。
	Clearable bool
}

var enum = func(options ...string) func(string) error {
	return func(v string) error {
		for _, o := range options {
			if v == o {
				return nil
			}
		}
		return fmt.Errorf("must be one of %s", strings.Join(options, "|"))
	}
}

var intRange = func(min, max int64) func(string) error {
	return func(v string) error {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fmt.Errorf("must be an integer")
		}
		if n < min || n > max {
			return fmt.Errorf("must be between %d and %d", min, max)
		}
		return nil
	}
}

var validURL = func(v string) error {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("must be an http(s) URL")
	}
	return nil
}

var nonEmpty = func(v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("must not be empty")
	}
	return nil
}

// Specs 是全部受支持的配置键。未列出的键拒绝读写。
var Specs = []Spec{
	{Key: "llm.base_url", Required: true, Validate: validURL},
	{Key: "llm.api_key", Secret: true, Required: true, Validate: nonEmpty},
	{Key: "llm.model", Required: true, Validate: nonEmpty},
	{Key: "llm.effort", Validate: enum("off", "low", "medium", "high")},
	{Key: "llm.timeout_ms", Validate: intRange(1000, 120000)},
	{Key: "wechat.bot_token", Secret: true, Clearable: true, Validate: nonEmpty},
	{Key: "wechat.baseurl", Validate: validURL},
	{Key: "wechat.ilink_bot_id", Clearable: true, Validate: nonEmpty},
	{Key: "wechat.ilink_user_id", Clearable: true, Validate: nonEmpty},
	{Key: "wechat.channel_version", Validate: nonEmpty},
	{Key: "retention.raw_days", Validate: intRange(1, 365)},
	{Key: "retention.reply_days", Validate: intRange(1, 365)},
}

func spec(key string) (Spec, bool) {
	for _, s := range Specs {
		if s.Key == key {
			return s, true
		}
	}
	return Spec{}, false
}

// Store 是带内存缓存的配置仓。
type Store struct {
	db    *sql.DB
	mu    sync.RWMutex
	cache map[string]string
}

func New(database *sql.DB) (*Store, error) {
	s := &Store{db: database, cache: map[string]string{}}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) reload() error {
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		m[k] = v
	}
	s.mu.Lock()
	s.cache = m
	s.mu.Unlock()
	return rows.Err()
}

// Get 返回配置值（未设置返回空串）。
func (s *Store) Get(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache[key]
}

// Int 返回整型配置，未设置或非法时返回 def。
func (s *Store) Int(key string, def int64) int64 {
	if n, err := strconv.ParseInt(s.Get(key), 10, 64); err == nil {
		return n
	}
	return def
}

// Item 是打码后的配置视图。
type Item struct {
	Key      string `json:"key"`
	Value    string `json:"value"` // 敏感项为 "***" + 末 4 位
	HasValue bool   `json:"has_value"`
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
}

func Mask(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 4 {
		return "***"
	}
	return "***" + v[len(v)-4:]
}

// View 返回全部键的打码视图。
func (s *Store) View() []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Item, 0, len(Specs))
	for _, sp := range Specs {
		v := s.cache[sp.Key]
		shown := v
		if sp.Secret && v != "" {
			shown = Mask(v)
		}
		items = append(items, Item{Key: sp.Key, Value: shown, HasValue: v != "", Secret: sp.Secret, Required: sp.Required})
	}
	return items
}

// Update 应用一批变更并落库（校验失败整体拒绝）。secret 键传空串表示保持不变。
func (s *Store) Update(changes map[string]string) error {
	type kv struct {
		key, value string
	}
	var applied []kv
	var cleared []string
	for key, value := range changes {
		sp, ok := spec(key)
		if !ok {
			return fmt.Errorf("unsupported settings key %q", key)
		}
		trimmed := strings.TrimSpace(value)
		if sp.Clearable && trimmed == "-" {
			cleared = append(cleared, key)
			continue
		}
		if sp.Secret && trimmed == "" {
			continue // 保持不变
		}
		value = trimmed
		if sp.Validate != nil {
			if err := sp.Validate(value); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
		applied = append(applied, kv{key, value})
	}
	if len(applied) == 0 && len(cleared) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, a := range applied {
		if _, err := tx.Exec(
			`INSERT INTO settings(key, value, updated_at) VALUES(?,?,?)
			 ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
			a.key, a.value, now); err != nil {
			tx.Rollback()
			return err
		}
	}
	for _, k := range cleared {
		if _, err := tx.Exec(`DELETE FROM settings WHERE key=?`, k); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.reload()
}

// Seed 写入首次启动种子值：仅当键当前无值且种子非空时生效。
func (s *Store) Seed(seeds map[string]string) error {
	for key, value := range seeds {
		if value == "" {
			continue
		}
		sp, ok := spec(key)
		if !ok {
			continue // 忽略未知种子键，避免环境变量残留破坏约束
		}
		if s.Get(key) != "" {
			continue
		}
		if sp.Secret {
			value = strings.TrimSpace(value)
		}
		if err := s.Update(map[string]string{key: value}); err != nil {
			return fmt.Errorf("seed %s: %w", key, err)
		}
	}
	return nil
}

var codeRe = regexp.MustCompile(`^[0-9]{6}$`)

// ValidBindCodeShape 校验绑定码形态（生成时也用它）。
func ValidBindCodeShape(code string) bool { return codeRe.MatchString(code) }
