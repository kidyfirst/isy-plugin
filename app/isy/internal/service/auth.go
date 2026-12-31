package service

import (
	"context"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/atreus/middleware/auth"
	authv1 "github.com/atreus-go/idl/auth/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// AuthService implements auth.v1.AuthServiceServer.
type AuthService struct {
	authv1.UnimplementedAuthServiceServer
	uc *biz.AuthUsecase
}

// NewAuthService creates an AuthService.
func NewAuthService(uc *biz.AuthUsecase) *AuthService {
	return &AuthService{uc: uc}
}

func (s *AuthService) RegisterDevice(ctx context.Context, req *authv1.RegisterDeviceRequest) (*authv1.RegisterDeviceReply, error) {
	user, token, err := s.uc.RegisterDevice(ctx, req.GetDeviceId(), req.GetDeviceName(), req.GetOs())
	if err != nil {
		return nil, err
	}
	return &authv1.RegisterDeviceReply{
		UserId:      user.UserID,
		DeviceId:    req.GetDeviceId(),
		AccessToken: token,
		IsGuest:     user.IsGuest,
	}, nil
}

func (s *AuthService) CreateDeviceCode(ctx context.Context, req *authv1.CreateDeviceCodeRequest) (*authv1.CreateDeviceCodeReply, error) {
	code, err := s.uc.CreateDeviceCode(ctx, req.GetDeviceId(), req.GetSuggestedEmail())
	if err != nil {
		return nil, err
	}
	return &authv1.CreateDeviceCodeReply{
		DeviceCode:      code.DeviceCode,
		UserCode:        code.UserCode,
		VerifyUrl:       "https://isy.local/login?code=" + code.UserCode,
		ExpiresAt:       timestamppb.New(code.ExpiresAt),
		IntervalSeconds: 5,
	}, nil
}

func (s *AuthService) PollDeviceToken(ctx context.Context, req *authv1.PollDeviceTokenRequest) (*authv1.PollDeviceTokenReply, error) {
	user, token, ready, err := s.uc.PollDeviceToken(ctx, req.GetDeviceCode(), req.GetDeviceId())
	if err != nil {
		return nil, err
	}
	if !ready {
		return &authv1.PollDeviceTokenReply{Ready: false}, nil
	}
	return &authv1.PollDeviceTokenReply{
		Ready:           true,
		UserId:          user.UserID,
		Email:           user.Email,
		AccessToken:     token,
		MergedGuestData: true,
	}, nil
}

func (s *AuthService) GetCurrentUser(ctx context.Context, _ *authv1.GetCurrentUserRequest) (*authv1.GetCurrentUserReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, authv1.ErrorInvalidCredentials("missing authenticated user")
	}
	user, err := s.uc.GetUser(ctx, principal.Subject)
	if err != nil {
		return nil, err
	}
	return &authv1.GetCurrentUserReply{
		UserId:    user.UserID,
		Email:     user.Email,
		IsGuest:   user.IsGuest,
		CreatedAt: timestamppb.New(user.CreatedAt),
	}, nil
}
