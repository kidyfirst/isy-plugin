// Package biz contains pure domain objects, repository interfaces, and business logic for app/isy.
package biz

import (
	"context"
	"time"

	"github.com/google/wire"
)

// ProviderSet is the Wire provider set for the biz layer.
var ProviderSet = wire.NewSet(
	NewAuthUsecase,
	NewSkillUsecase,
	NewJobUsecase,
	NewPushUsecase,
)

// Transaction executes a function inside a storage transaction boundary.
type Transaction interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// ListOption configures deterministic pagination for repository queries.
type ListOption struct {
	Offset int
	Limit  int
}

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// ResolveListOption clamps pagination parameters to safe defaults.
func ResolveListOption(offset, limit int) ListOption {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	return ListOption{Offset: offset, Limit: limit}
}

// ClockFunc allows deterministic time injection in domain logic and tests.
type ClockFunc func() time.Time
