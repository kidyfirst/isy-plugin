package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

type authRepo struct {
	data *Data
}

// NewAuthRepo returns a biz.AuthRepo implementation backed by SQLite.
func NewAuthRepo(data *Data) biz.AuthRepo {
	return &authRepo{data: data}
}

func (r *authRepo) CreateGuestUser(ctx context.Context, user *biz.User, device *biz.Device) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := r.data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO users (user_id, email, is_guest, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		user.UserID, user.Email, user.IsGuest, user.CreatedAt, user.UpdatedAt,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO devices (device_id, user_id, device_name, os, token_hash, last_seen_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		device.DeviceID, device.UserID, device.DeviceName, device.OS, device.TokenHash, device.LastSeenAt, device.CreatedAt,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *authRepo) GetUserByID(ctx context.Context, userID string) (*biz.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var u biz.User
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT user_id, email, is_guest, created_at, updated_at FROM users WHERE user_id = ?`,
		userID,
	).Scan(&u.UserID, &u.Email, &u.IsGuest, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, biz.ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *authRepo) GetDeviceByTokenHash(ctx context.Context, tokenHash string) (*biz.Device, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var d biz.Device
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT device_id, user_id, device_name, os, token_hash, last_seen_at, created_at FROM devices WHERE token_hash = ?`,
		tokenHash,
	).Scan(&d.DeviceID, &d.UserID, &d.DeviceName, &d.OS, &d.TokenHash, &d.LastSeenAt, &d.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, biz.ErrInvalidCredentials
		}
		return nil, err
	}
	return &d, nil
}

func (r *authRepo) ListUsers(ctx context.Context, query string, opt biz.ListOption) ([]biz.AdminUserSummary, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	q := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	where := ""
	args := make([]any, 0, 4)
	if strings.TrimSpace(query) != "" {
		where = "WHERE LOWER(user_id) LIKE ? OR LOWER(email) LIKE ?"
		args = append(args, q, q)
	}
	var total int
	if err := r.data.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any(nil), args...), opt.Limit, opt.Offset)
	rows, err := r.data.db.QueryContext(
		ctx,
		"SELECT user_id, email, is_guest, created_at, updated_at FROM users "+where+" ORDER BY created_at DESC, user_id ASC LIMIT ? OFFSET ?",
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.AdminUserSummary, 0)
	for rows.Next() {
		var u biz.AdminUserSummary
		if err := rows.Scan(&u.UserID, &u.Email, &u.IsGuest, &u.CreatedAt, &u.LastActiveAt); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	_ = rows.Close()

	// Query per-user skill breakdowns after closing rows to avoid holding the single SQLite connection.
	for i := range out {
		sRows, err := r.data.db.QueryContext(ctx, `SELECT source_breakdown FROM skill_profiles WHERE user_id = ?`, out[i].UserID)
		if err != nil {
			continue
		}
		agentSet := make(map[string]struct{})
		count := 0
		for sRows.Next() {
			count++
			var raw string
			if err := sRows.Scan(&raw); err == nil {
				m := map[string]int{}
				if json.Unmarshal([]byte(raw), &m) == nil {
					for a := range m {
						agentSet[a] = struct{}{}
					}
				}
			}
		}
		_ = sRows.Close()
		out[i].SkillCount = count
		for a := range agentSet {
			out[i].ActiveAgents = append(out[i].ActiveAgents, a)
		}
		sort.Strings(out[i].ActiveAgents)
	}
	return out, total, nil
}

func (r *authRepo) SaveDeviceCode(ctx context.Context, code *biz.DeviceAuthCode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO device_auth_codes
		 (device_code, user_code, device_id, suggested_email, approved_email, approved_user_id, status, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code.DeviceCode, code.UserCode, code.DeviceID, code.SuggestedEmail,
		code.ApprovedEmail, code.ApprovedUserID, code.Status, code.ExpiresAt, code.CreatedAt,
	)
	return err
}

func (r *authRepo) GetDeviceCode(ctx context.Context, deviceCode string) (*biz.DeviceAuthCode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var c biz.DeviceAuthCode
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT device_code, user_code, device_id, suggested_email, approved_email, approved_user_id, status, expires_at, created_at
		 FROM device_auth_codes WHERE device_code = ?`,
		deviceCode,
	).Scan(&c.DeviceCode, &c.UserCode, &c.DeviceID, &c.SuggestedEmail, &c.ApprovedEmail, &c.ApprovedUserID, &c.Status, &c.ExpiresAt, &c.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, biz.ErrDeviceCodeExpired
		}
		return nil, err
	}
	return &c, nil
}

func (r *authRepo) BindDeviceToUser(ctx context.Context, deviceID, userID, email, newTokenHash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	tx, err := r.data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(
		ctx,
		`UPDATE devices SET user_id = ?, token_hash = ?, last_seen_at = ? WHERE device_id = ?`,
		userID, newTokenHash, now, deviceID,
	)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return biz.ErrInvalidCredentials
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE users SET email = ?, is_guest = 0, updated_at = ? WHERE user_id = ?`,
		email, now, userID,
	); err != nil {
		return err
	}
	return tx.Commit()
}
