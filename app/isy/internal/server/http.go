package server

import (
	"context"
	"os"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/app/isy/internal/service"
	"github.com/atreus-go/atreus/log"
	"github.com/atreus-go/atreus/middleware/auth"
	ahttp "github.com/atreus-go/atreus/transport/http"
	authv1 "github.com/atreus-go/idl/auth/v1"
	jobv1 "github.com/atreus-go/idl/job/v1"
	pushv1 "github.com/atreus-go/idl/push/v1"
	skillv1 "github.com/atreus-go/idl/skill/v1"
)

// NewHTTPServer builds the public Atreus HTTP server for plugin CLI requests.
func NewHTTPServer(
	logger log.Logger,
	authUC *biz.AuthUsecase,
	authSvc *service.AuthService,
	skillSvc *service.SkillService,
	jobSvc *service.JobService,
	pushSvc *service.PushService,
) *ahttp.Server {
	addr := os.Getenv("ATREUS_HTTP_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8000"
	}

	userAuth := auth.Server(
		auth.WithRequired(true),
		auth.WithSkipOperations(
			"/auth.v1.AuthService/RegisterDevice",
			"/auth.v1.AuthService/CreateDeviceCode",
			"/auth.v1.AuthService/PollDeviceToken",
		),
		auth.WithVerifier(func(ctx context.Context, token string) (*auth.Principal, error) {
			user, device, err := authUC.ResolveUserByToken(ctx, token)
			if err != nil {
				return nil, err
			}
			return &auth.Principal{
				Subject: user.UserID,
				Claims: map[string]string{
					"scope":     "user",
					"device_id": device.DeviceID,
				},
			}, nil
		}),
	)

	srv := ahttp.NewServer(
		ahttp.WithAddress(addr),
		ahttp.WithTimeout(5*time.Second),
		ahttp.WithLogger(logger),
		ahttp.WithMiddleware(userAuth),
	)
	authv1.RegisterAuthServiceHTTPServer(srv, authSvc)
	skillv1.RegisterSkillServiceHTTPServer(srv, skillSvc)
	jobv1.RegisterJobServiceHTTPServer(srv, jobSvc)
	pushv1.RegisterPushServiceHTTPServer(srv, pushSvc)
	return srv
}
