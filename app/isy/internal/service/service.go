// Package service adapts Protobuf DTOs to pure biz domain objects for app/isy.
package service

import "github.com/google/wire"

// ProviderSet is the Wire provider set for the service layer.
var ProviderSet = wire.NewSet(
	NewAuthService,
	NewSkillService,
	NewJobService,
	NewPushService,
)
