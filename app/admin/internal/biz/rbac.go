// Package biz contains pure domain objects and RBAC policy logic for app/admin.
package biz

import (
	"errors"
	"slices"
	"time"
)

// Preset admin roles aligned with deploy/sql/admin_init.sql.
const (
	RoleSuperAdmin = "super_admin"
	RoleOperator   = "operator"
	RoleAnalyst    = "analyst"
)

var (
	ErrForbidden          = errors.New("admin permission denied")
	ErrInvalidCredentials = errors.New("invalid admin credentials")
)

// AdminAccount represents an administrator principal without transport/storage tags.
type AdminAccount struct {
	AdminID     string
	Username    string
	DisplayName string
	Role        string
	Permissions []string
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AuditLog records privileged admin actions and profile accesses.
type AuditLog struct {
	ID        int64
	AdminID   string
	Username  string
	Action    string
	TargetID  string
	Summary   string
	IP        string
	CreatedAt time.Time
}

// HasPermission reports whether granted permissions satisfy required.
func HasPermission(granted []string, required string) bool {
	if required == "" {
		return true
	}
	return slices.Contains(granted, "*") || slices.Contains(granted, required)
}
