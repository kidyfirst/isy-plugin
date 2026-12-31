package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/atreus-go/atreus/log"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrDeviceCodePending  = errors.New("device authorization still pending")
	ErrDeviceCodeExpired  = errors.New("device authorization code expired")
)

// User represents a platform user account (guest or verified email).
type User struct {
	UserID    string
	Email     string
	IsGuest   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Device represents a registered local CLI installation bound to a User.
type Device struct {
	DeviceID   string
	UserID     string
	DeviceName string
	OS         string
	TokenHash  string
	LastSeenAt time.Time
	CreatedAt  time.Time
}

// DeviceAuthCode tracks an OAuth-style device flow login request.
type DeviceAuthCode struct {
	DeviceCode     string
	UserCode       string
	DeviceID       string
	SuggestedEmail string
	ApprovedEmail  string
	ApprovedUserID string
	Status         string
	ExpiresAt      time.Time
	CreatedAt      time.Time
}

// AdminUserSummary aggregates read-only user info for the admin console.
type AdminUserSummary struct {
	UserID       string
	Email        string
	IsGuest      bool
	SkillCount   int
	ActiveAgents []string
	LastActiveAt time.Time
	CreatedAt    time.Time
}

// AuthRepo persists users, devices, and device flow codes.
type AuthRepo interface {
	CreateGuestUser(ctx context.Context, user *User, device *Device) error
	GetUserByID(ctx context.Context, userID string) (*User, error)
	GetDeviceByTokenHash(ctx context.Context, tokenHash string) (*Device, error)
	ListUsers(ctx context.Context, query string, opt ListOption) ([]AdminUserSummary, int, error)
	SaveDeviceCode(ctx context.Context, code *DeviceAuthCode) error
	GetDeviceCode(ctx context.Context, deviceCode string) (*DeviceAuthCode, error)
	BindDeviceToUser(ctx context.Context, deviceID, userID, email, newTokenHash string) error
}

// AuthUsecase handles device registration, token verification, and identity lookup.
type AuthUsecase struct {
	repo AuthRepo
	log  *log.Helper
}

// NewAuthUsecase creates an AuthUsecase.
func NewAuthUsecase(repo AuthRepo, logger log.Logger) *AuthUsecase {
	return &AuthUsecase{
		repo: repo,
		log:  log.NewHelper(logger),
	}
}

// HashToken hashes raw bearer tokens with SHA-256 before persistence or lookup.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func randomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// RegisterDevice creates a guest user and issues a persistent device bearer token.
func (uc *AuthUsecase) RegisterDevice(ctx context.Context, deviceID, deviceName, osName string) (*User, string, error) {
	now := time.Now().UTC()
	userSuffix, err := randomHex(8)
	if err != nil {
		return nil, "", fmt.Errorf("generate user id: %w", err)
	}
	tokenSuffix, err := randomHex(24)
	if err != nil {
		return nil, "", fmt.Errorf("generate device token: %w", err)
	}

	user := &User{
		UserID:    "usr_" + userSuffix,
		IsGuest:   true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	rawToken := "sr_dev_" + tokenSuffix
	device := &Device{
		DeviceID:   deviceID,
		UserID:     user.UserID,
		DeviceName: deviceName,
		OS:         osName,
		TokenHash:  HashToken(rawToken),
		LastSeenAt: now,
		CreatedAt:  now,
	}

	if err := uc.repo.CreateGuestUser(ctx, user, device); err != nil {
		return nil, "", err
	}
	uc.log.WithContext(ctx).Infow("msg", "registered guest device", "user_id", user.UserID, "device_id", deviceID)
	return user, rawToken, nil
}

// ResolveUserByToken validates a raw bearer token and returns the owning User and Device.
func (uc *AuthUsecase) ResolveUserByToken(ctx context.Context, rawToken string) (*User, *Device, error) {
	if rawToken == "" {
		return nil, nil, ErrInvalidCredentials
	}
	device, err := uc.repo.GetDeviceByTokenHash(ctx, HashToken(rawToken))
	if err != nil {
		return nil, nil, ErrInvalidCredentials
	}
	user, err := uc.repo.GetUserByID(ctx, device.UserID)
	if err != nil {
		return nil, nil, ErrUserNotFound
	}
	return user, device, nil
}

// GetUser returns a user by ID.
func (uc *AuthUsecase) GetUser(ctx context.Context, userID string) (*User, error) {
	return uc.repo.GetUserByID(ctx, userID)
}

// CreateDeviceCode starts an OAuth Device Flow session.
func (uc *AuthUsecase) CreateDeviceCode(ctx context.Context, deviceID, suggestedEmail string) (*DeviceAuthCode, error) {
	deviceCode, err := randomHex(16)
	if err != nil {
		return nil, fmt.Errorf("generate device code: %w", err)
	}
	userCodeRaw, err := randomHex(4)
	if err != nil {
		return nil, fmt.Errorf("generate user code: %w", err)
	}
	now := time.Now().UTC()
	code := &DeviceAuthCode{
		DeviceCode:     deviceCode,
		UserCode:       userCodeRaw[:4] + "-" + userCodeRaw[4:],
		DeviceID:       deviceID,
		SuggestedEmail: suggestedEmail,
		Status:         "pending",
		ExpiresAt:      now.Add(10 * time.Minute),
		CreatedAt:      now,
	}
	if err := uc.repo.SaveDeviceCode(ctx, code); err != nil {
		return nil, err
	}
	return code, nil
}

// PollDeviceToken checks whether the device flow code has been approved.
func (uc *AuthUsecase) PollDeviceToken(ctx context.Context, deviceCode, deviceID string) (*User, string, bool, error) {
	code, err := uc.repo.GetDeviceCode(ctx, deviceCode)
	if err != nil {
		return nil, "", false, err
	}
	if code.DeviceID != deviceID {
		return nil, "", false, ErrInvalidCredentials
	}
	if time.Now().UTC().After(code.ExpiresAt) {
		return nil, "", false, ErrDeviceCodeExpired
	}
	if code.Status != "approved" || code.ApprovedUserID == "" {
		return nil, "", false, nil
	}
	tokenSuffix, err := randomHex(24)
	if err != nil {
		return nil, "", false, fmt.Errorf("generate pat: %w", err)
	}
	rawToken := "sr_pat_" + tokenSuffix
	if err := uc.repo.BindDeviceToUser(ctx, deviceID, code.ApprovedUserID, code.ApprovedEmail, HashToken(rawToken)); err != nil {
		return nil, "", false, err
	}
	user, err := uc.repo.GetUserByID(ctx, code.ApprovedUserID)
	if err != nil {
		return nil, "", false, err
	}
	return user, rawToken, true, nil
}

// ListUsers returns paginated user summaries for app/admin.
func (uc *AuthUsecase) ListUsers(ctx context.Context, query string, offset, limit int) ([]AdminUserSummary, int, error) {
	return uc.repo.ListUsers(ctx, query, ResolveListOption(offset, limit))
}
