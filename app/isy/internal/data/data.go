// Package data implements biz repository interfaces backed by SQLite (WAL mode).
// Deployable SQL schema is maintained in deploy/sql/isy_init.sql.
package data

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"github.com/atreus-go/app/isy/internal/data/notifier"
	adb "github.com/atreus-go/atreus/db"
	"github.com/google/wire"
	_ "modernc.org/sqlite" // Pure-Go SQLite driver (no CGO required).
)

// ProviderSet is the Wire provider set for the data layer.
var ProviderSet = wire.NewSet(
	NewData,
	notifier.NewDefaultRegistry,
	NewAuthRepo,
	NewSkillRepo,
	NewJobRepo,
	NewPushRepo,
)

// Data holds the SQLite database handle for app/isy.
type Data struct {
	db *sql.DB
}

func resolveIsyDBPath() string {
	if p := os.Getenv("ISY_DB_PATH"); p != "" {
		return p
	}
	return filepath.Join("data", "isy.db")
}

func resolveIsyInitSQL() string {
	if p := os.Getenv("ISY_INIT_SQL"); p != "" {
		return p
	}
	return filepath.Join("..", "..", "deploy", "sql", "isy_init.sql")
}

func resolveIsyMigrationsDir() string {
	if p := os.Getenv("ISY_MIGRATIONS_DIR"); p != "" {
		return p
	}
	candidates := []string{
		filepath.Join("migrations", "isy"),
		filepath.Join("..", "..", "deploy", "migrations", "isy"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return ""
}

// NewData opens the SQLite WAL database, applies base schema if needed, and runs
// all pending forward-only versioned migrations from deploy/migrations/isy.
func NewData() (*Data, func(), error) {
	d, cleanup, err := OpenSQLite(resolveIsyDBPath(), resolveIsyInitSQL())
	if err != nil {
		return nil, nil, err
	}
	if migDir := resolveIsyMigrationsDir(); migDir != "" {
		if _, err := adb.Up(context.Background(), d.db, migDir); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("run isy migrations: %w", err)
		}
	}
	return d, cleanup, nil
}

// OpenSQLite opens a SQLite WAL database at dbPath (supports ":memory:" for tests).
func OpenSQLite(dbPath, initSQLPath string) (*Data, func(), error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, nil, fmt.Errorf("create isy db dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open isy sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, nil, fmt.Errorf("apply pragma %q: %w", pragma, err)
		}
	}

	if initSQLPath != "" {
		schema, err := os.ReadFile(initSQLPath)
		if err != nil {
			_ = db.Close()
			return nil, nil, fmt.Errorf("read init sql %q: %w", initSQLPath, err)
		}
		if _, err := db.Exec(string(schema)); err != nil {
			_ = db.Close()
			return nil, nil, fmt.Errorf("exec init sql: %w", err)
		}
	}

	return &Data{db: db}, func() { _ = db.Close() }, nil
}
