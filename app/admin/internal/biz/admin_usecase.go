package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/atreus-go/atreus/log"
)

var (
	ErrAdminNotFound = errors.New("admin account not found")
)

// AdminRepo persists admin accounts, role permissions, and audit logs.
type AdminRepo interface {
	GetAccountByUsername(ctx context.Context, username string) (*AdminAccount, string, error)
	GetAccountByID(ctx context.Context, adminID string) (*AdminAccount, error)
	ListAccounts(ctx context.Context, offset, limit int) ([]AdminAccount, int, error)
	UpsertAccount(ctx context.Context, acc *AdminAccount, passwordHash string) (*AdminAccount, error)
	GetRolePermissions(ctx context.Context, roleCode string) ([]string, error)
	AppendAuditLog(ctx context.Context, entry *AuditLog) error
	ListAuditLogs(ctx context.Context, action, adminID string, offset, limit int) ([]AuditLog, int, error)
	SaveSession(ctx context.Context, tokenHash, adminID string, expiresAt time.Time) error
	ResolveSession(ctx context.Context, tokenHash string) (string, error)
}

// AdminUsecase manages admin authentication, RBAC accounts, and audit logging.
type AdminUsecase struct {
	repo AdminRepo
	log  *log.Helper
}

// NewAdminUsecase creates an AdminUsecase.
func NewAdminUsecase(repo AdminRepo, logger log.Logger) *AdminUsecase {
	return &AdminUsecase{
		repo: repo,
		log:  log.NewHelper(logger),
	}
}

// HashSecret produces a deterministic SHA-256 hex digest for tokens/passwords in MVP.
func HashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Login validates admin credentials and issues a session bearer token.
func (uc *AdminUsecase) Login(ctx context.Context, username, password string) (*AdminAccount, string, time.Time, error) {
	acc, passHash, err := uc.repo.GetAccountByUsername(ctx, username)
	if err != nil {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}
	if !acc.Enabled || HashSecret(password) != passHash {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}
	perms, err := uc.repo.GetRolePermissions(ctx, acc.Role)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	acc.Permissions = perms

	tokSuffix, err := randomHex(24)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("generate admin token: %w", err)
	}
	rawToken := "adm_" + tokSuffix
	expiresAt := time.Now().UTC().Add(12 * time.Hour)
	if err := uc.repo.SaveSession(ctx, HashSecret(rawToken), acc.AdminID, expiresAt); err != nil {
		return nil, "", time.Time{}, err
	}
	_ = uc.repo.AppendAuditLog(ctx, &AuditLog{
		AdminID:   acc.AdminID,
		Username:  acc.Username,
		Action:    "admin.login",
		TargetID:  acc.AdminID,
		Summary:   "administrator logged in",
		CreatedAt: time.Now().UTC(),
	})
	return acc, rawToken, expiresAt, nil
}

// VerifyToken resolves an admin bearer token into an AdminAccount with permissions.
func (uc *AdminUsecase) VerifyToken(ctx context.Context, rawToken string) (*AdminAccount, error) {
	adminID, err := uc.repo.ResolveSession(ctx, HashSecret(rawToken))
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	acc, err := uc.repo.GetAccountByID(ctx, adminID)
	if err != nil || !acc.Enabled {
		return nil, ErrInvalidCredentials
	}
	perms, err := uc.repo.GetRolePermissions(ctx, acc.Role)
	if err != nil {
		return nil, err
	}
	acc.Permissions = perms
	return acc, nil
}

// GetAccount loads an admin account with resolved role permissions.
func (uc *AdminUsecase) GetAccount(ctx context.Context, adminID string) (*AdminAccount, error) {
	acc, err := uc.repo.GetAccountByID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	perms, err := uc.repo.GetRolePermissions(ctx, acc.Role)
	if err != nil {
		return nil, err
	}
	acc.Permissions = perms
	return acc, nil
}

// ListAccounts returns paginated admin accounts.
func (uc *AdminUsecase) ListAccounts(ctx context.Context, offset, limit int) ([]AdminAccount, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return uc.repo.ListAccounts(ctx, offset, limit)
}

// UpsertAccount creates or updates an administrator account.
func (uc *AdminUsecase) UpsertAccount(ctx context.Context, actor *AdminAccount, target *AdminAccount, rawPassword string) (*AdminAccount, error) {
	var passHash string
	if rawPassword != "" {
		passHash = HashSecret(rawPassword)
	}
	saved, err := uc.repo.UpsertAccount(ctx, target, passHash)
	if err != nil {
		return nil, err
	}
	perms, _ := uc.repo.GetRolePermissions(ctx, saved.Role)
	saved.Permissions = perms
	if actor != nil {
		uc.RecordAudit(ctx, actor, "admin.account.upsert", saved.AdminID, saved.Username+":"+saved.Role)
	}
	return saved, nil
}

// RecordAudit writes an audit log entry for privileged operations and profile reads.
func (uc *AdminUsecase) RecordAudit(ctx context.Context, actor *AdminAccount, action, targetID, summary string) {
	if actor == nil {
		return
	}
	if err := uc.repo.AppendAuditLog(ctx, &AuditLog{
		AdminID:   actor.AdminID,
		Username:  actor.Username,
		Action:    action,
		TargetID:  targetID,
		Summary:   summary,
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		uc.log.WithContext(ctx).Errorw("msg", "append audit log failed", "action", action, "err", err)
	}
}

// ListAuditLogs returns paginated audit trail entries.
func (uc *AdminUsecase) ListAuditLogs(ctx context.Context, action, adminID string, offset, limit int) ([]AuditLog, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return uc.repo.ListAuditLogs(ctx, action, adminID, offset, limit)
}
