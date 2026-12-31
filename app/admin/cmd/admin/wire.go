//go:build wireinject

package main

import (
	"github.com/atreus-go/app/admin/internal/biz"
	"github.com/atreus-go/app/admin/internal/data"
	"github.com/atreus-go/app/admin/internal/server"
	"github.com/atreus-go/app/admin/internal/service"
	"github.com/atreus-go/atreus"
	"github.com/atreus-go/atreus/log"
	"github.com/google/wire"
)

func wireApp(logger log.Logger) (*atreus.App, func(), error) {
	panic(wire.Build(
		data.ProviderSet,
		biz.ProviderSet,
		service.ProviderSet,
		server.ProviderSet,
		newApp,
	))
}
