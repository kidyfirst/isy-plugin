//go:build wireinject

package main

import (
	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/app/isy/internal/data"
	"github.com/atreus-go/app/isy/internal/server"
	"github.com/atreus-go/app/isy/internal/service"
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
