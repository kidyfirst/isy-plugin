// Package biz contains pure domain objects, RBAC policies, and usecases for app/admin.
package biz

import "github.com/google/wire"

// ProviderSet is the Wire provider set for the admin biz layer.
var ProviderSet = wire.NewSet(NewAdminUsecase)
