// Package data implements admin RBAC/audit persistence backed by SQLite (WAL mode).
// Deployable SQL schema is maintained in deploy/sql/admin_init.sql.
package data

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/atreus-go/app/admin/internal/biz"
	adb "github.com/atreus-go/atreus/db"
	"github.com/google/wire"
	_ "modernc.org/sqlite" // Pure-Go SQLite driver (no CGO required).
)

// ProviderSet is the Wire provider set for the admin data layer.
var ProviderSet = wire.NewSet(NewData, NewAdminRepo)

type adminSessionPO struct {
	tokenHash string
	adminID   string
	expiresAt time.Time
}

// Data holds the SQLite database handle for app/admin.
type Data struct {
	db *sql.DB
}

func hashBootstrapSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func resolveAdminDBPath() string {
	if p := os.Getenv("ADMIN_DB_PATH"); p != "" {
		return p
	}
	return filepath.Join("data", "admin.db")
}

func resolveAdminInitSQL() string {
	if p := os.Getenv("ADMIN_INIT_SQL"); p != "" {
		return p
	}
	return filepath.Join("..", "..", "deploy", "sql", "admin_init.sql")
}

func resolveAdminMigrationsDir() string {
	if p := os.Getenv("ADMIN_MIGRATIONS_DIR"); p != "" {
		return p
	}
	candidates := []string{
		filepath.Join("migrations", "admin"),
		filepath.Join("..", "..", "deploy", "migrations", "admin"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return ""
}

// NewData opens the SQLite WAL database, applies admin_init.sql idempotently,
// runs all pending forward-only versioned migrations, and optionally seeds a bootstrap super_admin.
func NewData() (*Data, func(), error) {
	dbPath := resolveAdminDBPath()
	d, cleanup, err := OpenSQLite(dbPath, resolveAdminInitSQL())
	if err != nil {
		return nil, nil, err
	}
	if migDir := resolveAdminMigrationsDir(); migDir != "" {
		if _, err := adb.Up(context.Background(), d.db, migDir); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("run admin migrations: %w", err)
		}
	}
	return d, cleanup, nil
}

// OpenSQLite opens a SQLite WAL database at dbPath (supports ":memory:" for tests).
func OpenSQLite(dbPath, initSQLPath string) (*Data, func(), error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, nil, fmt.Errorf("create admin db dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open admin sqlite: %w", err)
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

	if u, p := os.Getenv("ATREUS_BOOTSTRAP_ADMIN_USER"), os.Getenv("ATREUS_BOOTSTRAP_ADMIN_PASSWORD"); u != "" && p != "" {
		if _, err := db.Exec(
			`INSERT OR IGNORE INTO admin_users (admin_id, username, display_name, password_hash, role_code, enabled) VALUES (?, ?, ?, ?, ?, 1)`,
			"adm_bootstrap", u, "Bootstrap Admin", hashBootstrapSecret(p), biz.RoleSuperAdmin,
		); err != nil {
			_ = db.Close()
			return nil, nil, fmt.Errorf("seed bootstrap admin: %w", err)
		}
	}

	cleanup := func() { _ = db.Close() }
	return &Data{db: db}, cleanup, nil
}

type adminRepo struct {
	data *Data
}

// NewAdminRepo returns a biz.AdminRepo implementation backed by SQLite.
func NewAdminRepo(data *Data) biz.AdminRepo {
	return &adminRepo{data: data}
}

func (r *adminRepo) GetAccountByUsername(ctx context.Context, username string) (*biz.AdminAccount, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	var acc biz.AdminAccount
	var passHash string
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT admin_id, username, display_name, password_hash, role_code, enabled, created_at, updated_at
		 FROM admin_users WHERE username = ?`,
		username,
	).Scan(&acc.AdminID, &acc.Username, &acc.DisplayName, &passHash, &acc.Role, &acc.Enabled, &acc.CreatedAt, &acc.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", biz.ErrAdminNotFound
		}
		return nil, "", err
	}
	return &acc, passHash, nil
}

func (r *adminRepo) GetAccountByID(ctx context.Context, adminID string) (*biz.AdminAccount, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var acc biz.AdminAccount
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT admin_id, username, display_name, role_code, enabled, created_at, updated_at
		 FROM admin_users WHERE admin_id = ?`,
		adminID,
	).Scan(&acc.AdminID, &acc.Username, &acc.DisplayName, &acc.Role, &acc.Enabled, &acc.CreatedAt, &acc.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, biz.ErrAdminNotFound
		}
		return nil, err
	}
	return &acc, nil
}

func (r *adminRepo) ListAccounts(ctx context.Context, offset, limit int) ([]biz.AdminAccount, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.data.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT admin_id, username, display_name, role_code, enabled, created_at, updated_at
		 FROM admin_users ORDER BY username ASC LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.AdminAccount, 0)
	for rows.Next() {
		var acc biz.AdminAccount
		if err := rows.Scan(&acc.AdminID, &acc.Username, &acc.DisplayName, &acc.Role, &acc.Enabled, &acc.CreatedAt, &acc.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		out = append(out, acc)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	_ = rows.Close()

	// Resolve role permissions after closing rows to avoid holding the single SQLite connection.
	for i := range out {
		perms, _ := r.GetRolePermissions(ctx, out[i].Role)
		out[i].Permissions = perms
	}
	return out, total, nil
}

func (r *adminRepo) UpsertAccount(ctx context.Context, acc *biz.AdminAccount, passwordHash string) (*biz.AdminAccount, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	existing, _, err := r.GetAccountByUsername(ctx, acc.Username)
	if err == nil {
		if passwordHash != "" {
			_, err = r.data.db.ExecContext(
				ctx,
				`UPDATE admin_users SET display_name = ?, role_code = ?, enabled = ?, password_hash = ?, updated_at = ? WHERE admin_id = ?`,
				acc.DisplayName, acc.Role, acc.Enabled, passwordHash, now, existing.AdminID,
			)
		} else {
			_, err = r.data.db.ExecContext(
				ctx,
				`UPDATE admin_users SET display_name = ?, role_code = ?, enabled = ?, updated_at = ? WHERE admin_id = ?`,
				acc.DisplayName, acc.Role, acc.Enabled, now, existing.AdminID,
			)
		}
		if err != nil {
			return nil, err
		}
		return r.GetAccountByID(ctx, existing.AdminID)
	}
	if !errors.Is(err, biz.ErrAdminNotFound) {
		return nil, err
	}

	id := acc.AdminID
	if id == "" {
		id = "adm_" + acc.Username
	}
	if _, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO admin_users (admin_id, username, display_name, password_hash, role_code, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, acc.Username, acc.DisplayName, passwordHash, acc.Role, acc.Enabled, now, now,
	); err != nil {
		return nil, err
	}
	return r.GetAccountByID(ctx, id)
}

func (r *adminRepo) GetRolePermissions(ctx context.Context, roleCode string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT permission FROM role_permissions WHERE role_code = ? ORDER BY permission ASC`,
		roleCode,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make([]string, 0)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	return perms, rows.Err()
}

func (r *adminRepo) AppendAuditLog(ctx context.Context, entry *biz.AuditLog) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO audit_logs (admin_id, username, action, target_id, summary, ip, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		entry.AdminID, entry.Username, entry.Action, entry.TargetID, entry.Summary, entry.IP, entry.CreatedAt,
	)
	return err
}

func (r *adminRepo) ListAuditLogs(ctx context.Context, action, adminID string, offset, limit int) ([]biz.AuditLog, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	where := "WHERE 1=1"
	args := make([]any, 0, 4)
	if action != "" {
		where += " AND action = ?"
		args = append(args, action)
	}
	if adminID != "" {
		where += " AND admin_id = ?"
		args = append(args, adminID)
	}

	var total int
	if err := r.data.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_logs "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any(nil), args...), limit, offset)
	rows, err := r.data.db.QueryContext(
		ctx,
		"SELECT id, admin_id, username, action, target_id, summary, ip, created_at FROM audit_logs "+where+" ORDER BY id DESC LIMIT ? OFFSET ?",
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.AuditLog, 0)
	for rows.Next() {
		var entry biz.AuditLog
		if err := rows.Scan(&entry.ID, &entry.AdminID, &entry.Username, &entry.Action, &entry.TargetID, &entry.Summary, &entry.IP, &entry.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, entry)
	}
	return out, total, rows.Err()
}

func (r *adminRepo) SaveSession(ctx context.Context, tokenHash, adminID string, expiresAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	exp := expiresAt.UTC()
	if _, err := r.data.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at <= ?`, now); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO admin_sessions (token_hash, admin_id, expires_at, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(token_hash) DO UPDATE SET admin_id = excluded.admin_id, expires_at = excluded.expires_at`,
		tokenHash, adminID, exp, now,
	)
	return err
}

func (r *adminRepo) ResolveSession(ctx context.Context, tokenHash string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var sess adminSessionPO
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT token_hash, admin_id, expires_at FROM admin_sessions WHERE token_hash = ?`,
		tokenHash,
	).Scan(&sess.tokenHash, &sess.adminID, &sess.expiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", biz.ErrInvalidCredentials
		}
		return "", err
	}
	if time.Now().UTC().After(sess.expiresAt.UTC()) {
		_, _ = r.data.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE token_hash = ?`, tokenHash)
		return "", biz.ErrInvalidCredentials
	}
	return sess.adminID, nil
}
