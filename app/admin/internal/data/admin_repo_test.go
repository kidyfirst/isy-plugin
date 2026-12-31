package data_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/atreus-go/app/admin/internal/biz"
	"github.com/atreus-go/app/admin/internal/data"
)

func TestAdminRepoRBACAndAuditTrail(t *testing.T) {
	d, cleanup, err := data.OpenSQLite(":memory:", "../../../../deploy/sql/admin_init.sql")
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	repo := data.NewAdminRepo(d)
	ctx := context.Background()

	acc, err := repo.UpsertAccount(ctx, &biz.AdminAccount{
		Username:    "ops_user",
		DisplayName: "Ops",
		Role:        biz.RoleOperator,
		Enabled:     true,
	}, "hash-123")
	if err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	perms, err := repo.GetRolePermissions(ctx, acc.Role)
	if err != nil {
		t.Fatalf("GetRolePermissions: %v", err)
	}
	if !biz.HasPermission(perms, "agent:write") || biz.HasPermission(perms, "rbac:manage") {
		t.Fatalf("unexpected operator permissions: %v", perms)
	}

	if err := repo.AppendAuditLog(ctx, &biz.AuditLog{
		AdminID:   acc.AdminID,
		Username:  acc.Username,
		Action:    "job.create",
		TargetID:  "job_1",
		Summary:   "created job",
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("AppendAuditLog: %v", err)
	}

	logs, total, err := repo.ListAuditLogs(ctx, "job.create", acc.AdminID, 0, 10)
	if err != nil || total != 1 || logs[0].TargetID != "job_1" {
		t.Fatalf("unexpected audit logs: %+v total=%d err=%v", logs, total, err)
	}

	accounts, accTotal, err := repo.ListAccounts(ctx, 0, 10)
	if err != nil || accTotal != 1 || len(accounts[0].Permissions) == 0 {
		t.Fatalf("ListAccounts failed: accounts=%+v total=%d err=%v", accounts, accTotal, err)
	}
}

func TestAdminSessionPersistsAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "admin.db")
	initSQL := "../../../../deploy/sql/admin_init.sql"
	ctx := context.Background()

	d1, cleanup1, err := data.OpenSQLite(dbPath, initSQL)
	if err != nil {
		t.Fatalf("OpenSQLite #1: %v", err)
	}
	repo1 := data.NewAdminRepo(d1)
	if err := repo1.SaveSession(ctx, "hash-active", "adm_1", time.Now().UTC().Add(time.Hour)); err != nil {
		cleanup1()
		t.Fatalf("SaveSession active: %v", err)
	}
	if err := repo1.SaveSession(ctx, "hash-expired", "adm_2", time.Now().UTC().Add(-time.Minute)); err != nil {
		cleanup1()
		t.Fatalf("SaveSession expired: %v", err)
	}
	cleanup1()

	// Reopen database to simulate restarting app/admin.
	d2, cleanup2, err := data.OpenSQLite(dbPath, initSQL)
	if err != nil {
		t.Fatalf("OpenSQLite #2: %v", err)
	}
	defer cleanup2()
	repo2 := data.NewAdminRepo(d2)

	adminID, err := repo2.ResolveSession(ctx, "hash-active")
	if err != nil || adminID != "adm_1" {
		t.Fatalf("expected active session to persist across restart, got adminID=%q err=%v", adminID, err)
	}

	if _, err := repo2.ResolveSession(ctx, "hash-expired"); !errors.Is(err, biz.ErrInvalidCredentials) {
		t.Fatalf("expected expired session error, got %v", err)
	}

	if _, err := repo2.ResolveSession(ctx, "hash-missing"); !errors.Is(err, biz.ErrInvalidCredentials) {
		t.Fatalf("expected missing session error, got %v", err)
	}
}
