package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"os"
	"time"

	"github.com/atreus-go/app/isy/internal/service"
	"github.com/atreus-go/atreus/log"
	"github.com/atreus-go/atreus/middleware/auth"
	agrpc "github.com/atreus-go/atreus/transport/grpc"
	authv1 "github.com/atreus-go/idl/auth/v1"
	jobv1 "github.com/atreus-go/idl/job/v1"
	pushv1 "github.com/atreus-go/idl/push/v1"
	skillv1 "github.com/atreus-go/idl/skill/v1"
)

// NewGRPCServer builds the internal Atreus gRPC server consumed by app/admin.
func NewGRPCServer(
	logger log.Logger,
	authSvc *service.AuthService,
	skillSvc *service.SkillService,
	jobSvc *service.JobService,
	pushSvc *service.PushService,
) *agrpc.Server {
	addr := os.Getenv("ATREUS_GRPC_ADDR")
	if addr == "" {
		// Default to loopback so internal gRPC RPCs are never accidentally exposed publicly.
		addr = "127.0.0.1:9000"
	}
	internalToken := os.Getenv("ATREUS_INTERNAL_SERVICE_TOKEN")

	internalAuth := auth.Server(
		auth.WithRequired(true),
		auth.WithVerifier(func(_ context.Context, token string) (*auth.Principal, error) {
			if internalToken == "" {
				return nil, errors.New("internal service token is not configured")
			}
			if subtle.ConstantTimeCompare([]byte(token), []byte(internalToken)) != 1 {
				return nil, errors.New("invalid internal service token")
			}
			return &auth.Principal{Subject: "app/admin", Claims: map[string]string{"scope": "internal"}}, nil
		}),
	)

	srv := agrpc.NewServer(
		agrpc.WithAddress(addr),
		agrpc.WithTimeout(5*time.Second),
		agrpc.WithLogger(logger),
		agrpc.WithMiddleware(internalAuth),
	)
	authv1.RegisterAuthServiceServer(srv, authSvc)
	skillv1.RegisterSkillServiceServer(srv, skillSvc)
	jobv1.RegisterJobServiceServer(srv, jobSvc)
	pushv1.RegisterPushServiceServer(srv, pushSvc)
	return srv
}
