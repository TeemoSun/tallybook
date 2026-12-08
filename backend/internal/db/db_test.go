package db_test

import (
	"database/sql"
	"testing"

	"github.com/TeemoSun/tallybook/backend/internal/db"
)

func TestMigrateCreatesSchemaAndSeeds(t *testing.T) {
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var version int
	if err := database.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != 5 {
		t.Fatalf("user_version = %d, want 5", version)
	}

	var categories int
	if err := database.QueryRow("SELECT COUNT(*) FROM categories").Scan(&categories); err != nil {
		t.Fatalf("count categories: %v", err)
	}
	if categories != 11 {
		t.Fatalf("seeded categories = %d, want 11", categories)
	}

	// 迁移重复执行必须幂等。
	if err := db.Migrate(database); err != nil {
		t.Fatalf("re-migrate: %v", err)
	}

	// 流水表可写入并读回（覆盖 CHECK 约束与 seq 唯一性）。
	_, err = database.Exec(
		`INSERT INTO transactions(seq, direction, amount_cents, txn_date, created_at, updated_at)
		 VALUES (1, 'expense', 2850, '2026-12-06', '2026-12-06T01:00:00Z', '2026-12-06T01:00:00Z')`)
	if err != nil {
		t.Fatalf("insert transaction: %v", err)
	}
	var amount int64
	if err := database.QueryRow("SELECT amount_cents FROM transactions WHERE seq=1").Scan(&amount); err != nil {
		t.Fatalf("query transaction: %v", err)
	}
	if amount != 2850 {
		t.Fatalf("amount = %d, want 2850", amount)
	}

	// 非法方向必须被 CHECK 拒绝。
	if _, err := database.Exec(
		`INSERT INTO transactions(seq, direction, amount_cents, txn_date, created_at, updated_at)
		 VALUES (2, 'transfer', 100, '2026-12-06', '2026-12-06T01:00:00Z', '2026-12-06T01:00:00Z')`); err == nil {
		t.Fatal("insert with invalid direction should fail")
	}

	// settings 默认值存在。
	var effort string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key='llm.effort'`).Scan(&effort); err != nil {
		t.Fatalf("read llm.effort: %v", err)
	}
	if effort != "low" {
		t.Fatalf("llm.effort = %q, want low", effort)
	}
}

func TestOpenCreatesWALDatabase(t *testing.T) {
	dir := t.TempDir()
	database, err := db.Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer database.Close()
	var mode string
	if err := database.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	if _, err := sql.Open("sqlite", "file:"+dir+"/probe.db?_pragma=foreign_keys(ON)"); err != nil {
		t.Fatalf("second open: %v", err)
	}
}
