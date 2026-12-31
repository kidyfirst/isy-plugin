// Package server wires Atreus HTTP and gRPC servers for app/admin.
package server

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/atreus-go/app/admin/internal/biz"
	"github.com/atreus-go/app/admin/internal/service"
	"github.com/atreus-go/atreus/log"
	"github.com/atreus-go/atreus/middleware/auth"
	agrpc "github.com/atreus-go/atreus/transport/grpc"
	ahttp "github.com/atreus-go/atreus/transport/http"
	adminv1 "github.com/atreus-go/idl/admin/v1"
	"github.com/google/wire"
)

// ProviderSet is the Wire provider set for the admin server layer.
var ProviderSet = wire.NewSet(NewHTTPServer, NewGRPCServer)

func adminAuthMiddleware(uc *biz.AdminUsecase) auth.Verifier {
	return func(ctx context.Context, token string) (*auth.Principal, error) {
		acc, err := uc.VerifyToken(ctx, token)
		if err != nil {
			return nil, err
		}
		return &auth.Principal{
			Subject: acc.AdminID,
			Claims: map[string]string{
				"scope":       "admin",
				"username":    acc.Username,
				"role":        acc.Role,
				"permissions": strings.Join(acc.Permissions, ","),
			},
		}, nil
	}
}

// NewHTTPServer builds the Atreus HTTP server serving web/admin via binary Protobuf POST.
func NewHTTPServer(logger log.Logger, uc *biz.AdminUsecase, svc *service.AdminService) *ahttp.Server {
	addr := os.Getenv("ATREUS_ADMIN_HTTP_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8001"
	}
	mw := auth.Server(
		auth.WithRequired(true),
		auth.WithSkipOperations("/admin.v1.AdminService/AdminLogin", "/admin.v1.AdminService/OpenJobByTicket"),
		auth.WithVerifier(adminAuthMiddleware(uc)),
	)
	srv := ahttp.NewServer(
		ahttp.WithAddress(addr),
		ahttp.WithTimeout(5*time.Second),
		ahttp.WithLogger(logger),
		ahttp.WithMiddleware(mw),
	)
	adminv1.RegisterAdminServiceHTTPServer(srv, svc)
	return srv
}

// NewGRPCServer builds the Atreus gRPC server for app/admin.
func NewGRPCServer(logger log.Logger, uc *biz.AdminUsecase, svc *service.AdminService) *agrpc.Server {
	addr := os.Getenv("ATREUS_ADMIN_GRPC_ADDR")
	if addr == "" {
		// Default to loopback so admin gRPC is never accidentally exposed publicly.
		addr = "127.0.0.1:9001"
	}
	mw := auth.Server(
		auth.WithRequired(true),
		auth.WithSkipOperations("/admin.v1.AdminService/AdminLogin", "/admin.v1.AdminService/OpenJobByTicket"),
		auth.WithVerifier(adminAuthMiddleware(uc)),
	)
	srv := agrpc.NewServer(
		agrpc.WithAddress(addr),
		agrpc.WithTimeout(5*time.Second),
		agrpc.WithLogger(logger),
		agrpc.WithMiddleware(mw),
	)
	adminv1.RegisterAdminServiceServer(srv, svc)
	return srv
}
