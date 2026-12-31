package data_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	adb "github.com/atreus-go/atreus/db"
	_ "modernc.org/sqlite"
)

func TestMigrateUpIsOrderedIdempotentAndTransactional(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "0001_create_items.sql"),
		[]byte(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "0002_seed_item.sql"),
		[]byte(`INSERT INTO items (id, name) VALUES (1, 'alpha');`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	sqlDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	ctx := context.Background()

	// First run applies both migrations in order.
	applied, err := adb.Up(ctx, sqlDB, dir)
	if err != nil {
		t.Fatalf("first Up failed: %v", err)
	}
	if len(applied) != 2 || applied[0] != "0001_create_items.sql" || applied[1] != "0002_seed_item.sql" {
		t.Fatalf("unexpected applied list: %v", applied)
	}

	// Second run is an idempotent no-op and preserves existing data.
	applied2, err := adb.Up(ctx, sqlDB, dir)
	if err != nil || len(applied2) != 0 {
		t.Fatalf("second Up want empty no-op, got %v err=%v", applied2, err)
	}

	var count int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected 1 preserved item, got count=%d err=%v", count, err)
	}

	// Failing migration rolls back and is not recorded.
	if err := os.WriteFile(
		filepath.Join(dir, "0003_bad.sql"),
		[]byte(`INSERT INTO items (id, name) VALUES (2, 'beta'); SELECT * FROM non_existent_table;`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := adb.Up(ctx, sqlDB, dir); err == nil {
		t.Fatalf("expected bad migration to fail")
	}
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected rollback leaving 1 item, got count=%d err=%v", count, err)
	}
	var migCount int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = '0003'`).Scan(&migCount); err != nil || migCount != 0 {
		t.Fatalf("expected failed migration 0003 not recorded, got %d err=%v", migCount, err)
	}
}
