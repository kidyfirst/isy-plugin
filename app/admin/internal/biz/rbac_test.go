package biz_test

import (
	"testing"

	"github.com/atreus-go/app/admin/internal/biz"
)

func TestHasPermission(t *testing.T) {
	tests := []struct {
		name     string
		perms    []string
		required string
		want     bool
	}{
		{"super_admin wildcard", []string{"*"}, "rbac:manage", true},
		{"operator job write", []string{"job:read", "job:write", "agent:write"}, "job:write", true},
		{"operator denied profile", []string{"job:read", "job:write"}, "profile:read", false},
		{"analyst profile read", []string{"user:read", "profile:read"}, "profile:read", true},
		{"analyst denied job delete", []string{"user:read", "profile:read"}, "job:delete", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := biz.HasPermission(tc.perms, tc.required)
			if got != tc.want {
				t.Errorf("HasPermission(%v, %q) = %v, want %v", tc.perms, tc.required, got, tc.want)
			}
		})
	}
}
