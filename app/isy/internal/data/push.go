package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

type pushRepo struct {
	data *Data
}

// NewPushRepo returns a biz.PushRepo implementation backed by SQLite.
func NewPushRepo(data *Data) biz.PushRepo {
	return &pushRepo{data: data}
}

func (r *pushRepo) GetPreference(ctx context.Context, userID string) (*biz.Preference, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p biz.Preference
	var citiesRaw, channelsRaw string
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT user_id, cities, min_salary_k, remote_only, daily_limit, quiet_hours, channels, updated_at
		 FROM preferences WHERE user_id = ?`,
		userID,
	).Scan(&p.UserID, &citiesRaw, &p.MinSalaryK, &p.RemoteOnly, &p.DailyLimit, &p.QuietHours, &channelsRaw, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(citiesRaw), &p.Cities)
	_ = json.Unmarshal([]byte(channelsRaw), &p.Channels)
	return &p, nil
}

func (r *pushRepo) SavePreference(ctx context.Context, pref *biz.Preference) (*biz.Preference, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	citiesJSON, _ := json.Marshal(pref.Cities)
	channelsJSON, _ := json.Marshal(pref.Channels)
	if _, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO preferences (user_id, cities, min_salary_k, remote_only, daily_limit, quiet_hours, channels, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET
		 cities = excluded.cities, min_salary_k = excluded.min_salary_k, remote_only = excluded.remote_only,
		 daily_limit = excluded.daily_limit, quiet_hours = excluded.quiet_hours, channels = excluded.channels,
		 updated_at = excluded.updated_at`,
		pref.UserID, string(citiesJSON), pref.MinSalaryK, pref.RemoteOnly,
		pref.DailyLimit, pref.QuietHours, string(channelsJSON), pref.UpdatedAt,
	); err != nil {
		return nil, err
	}
	res := *pref
	return &res, nil
}

func (r *pushRepo) CreateNotification(ctx context.Context, msg *biz.NotificationMessage) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	res, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO notifications (user_id, job_id, title, summary, score, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		msg.UserID, msg.JobID, msg.Title, msg.Summary, msg.Score, msg.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *pushRepo) SaveDelivery(ctx context.Context, d *biz.NotificationDelivery) (*biz.NotificationDelivery, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var reachedAt any
	if d.ReachedAt != nil {
		reachedAt = *d.ReachedAt
	}
	res, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO notification_deliveries
		 (notification_id, user_id, channel_type, target, status, is_reached, attempt_count, external_msg_id, last_error, reached_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (notification_id, channel_type) DO UPDATE SET
		 status = excluded.status, is_reached = excluded.is_reached, attempt_count = excluded.attempt_count,
		 external_msg_id = excluded.external_msg_id, last_error = excluded.last_error,
		 reached_at = excluded.reached_at, updated_at = excluded.updated_at`,
		d.NotificationID, d.UserID, d.ChannelType, d.Target, d.Status, d.IsReached,
		d.AttemptCount, d.ExternalMsgID, d.LastError, reachedAt, d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	out := *d
	if out.ID == 0 {
		out.ID, _ = res.LastInsertId()
	}
	return &out, nil
}

func (r *pushRepo) ListDeliveries(ctx context.Context, userID, channelType string, opt biz.ListOption) ([]biz.NotificationDelivery, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	where := "WHERE user_id = ?"
	args := []any{userID}
	if channelType != "" {
		where += " AND channel_type = ?"
		args = append(args, channelType)
	}
	var total int
	if err := r.data.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notification_deliveries "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any(nil), args...), opt.Limit, opt.Offset)
	rows, err := r.data.db.QueryContext(
		ctx,
		"SELECT id, notification_id, user_id, channel_type, target, status, is_reached, attempt_count, external_msg_id, last_error, reached_at, updated_at FROM notification_deliveries "+where+" ORDER BY id DESC LIMIT ? OFFSET ?",
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.NotificationDelivery, 0)
	for rows.Next() {
		var d biz.NotificationDelivery
		var reached sql.NullTime
		if err := rows.Scan(&d.ID, &d.NotificationID, &d.UserID, &d.ChannelType, &d.Target, &d.Status, &d.IsReached, &d.AttemptCount, &d.ExternalMsgID, &d.LastError, &reached, &d.UpdatedAt); err != nil {
			return nil, 0, err
		}
		if reached.Valid {
			t := reached.Time
			d.ReachedAt = &t
		}
		out = append(out, d)
	}
	return out, total, rows.Err()
}

func (r *pushRepo) MarkInAppReached(ctx context.Context, userID string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	res, err := r.data.db.ExecContext(
		ctx,
		`UPDATE notification_deliveries
		 SET status = ?, is_reached = 1, reached_at = ?, updated_at = ?
		 WHERE user_id = ? AND channel_type = 'in_app' AND is_reached = 0`,
		biz.DeliveryStatusDelivered, now, now, userID,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (r *pushRepo) CreateOpenTicket(ctx context.Context, notificationID int64, userID, jobID, ticket string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO notification_open_tickets (ticket, notification_id, user_id, job_id, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		ticket, notificationID, userID, jobID, time.Now().UTC(),
	)
	return err
}

func (r *pushRepo) GetOpenTicket(ctx context.Context, ticket string) (*biz.OpenTicket, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var t biz.OpenTicket
	var opened sql.NullTime
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT t.ticket, t.notification_id, t.user_id, t.job_id, t.opened_at, t.created_at
		 FROM notification_open_tickets t
		 JOIN notifications n ON n.id = t.notification_id
		 WHERE t.ticket = ? AND n.user_id = t.user_id AND n.job_id = t.job_id`,
		ticket,
	).Scan(&t.Ticket, &t.NotificationID, &t.UserID, &t.JobID, &opened, &t.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if opened.Valid {
		ot := opened.Time
		t.OpenedAt = &ot
	}
	return &t, nil
}

func (r *pushRepo) MarkTicketOpened(ctx context.Context, ticket string, openedAt time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	res, err := r.data.db.ExecContext(
		ctx,
		`UPDATE notification_open_tickets
		 SET opened_at = ?
		 WHERE ticket = ? AND opened_at IS NULL`,
		openedAt, ticket,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *pushRepo) ListUnreachedInAppNotifications(ctx context.Context, userID string, limit int) ([]biz.UnreachedInAppNotification, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT n.id, n.user_id, n.job_id, n.title, n.summary, n.score, COALESCE(t.ticket, ''), n.created_at
		 FROM notifications n
		 JOIN notification_deliveries d ON d.notification_id = n.id AND d.channel_type = 'in_app'
		 LEFT JOIN notification_open_tickets t ON t.notification_id = n.id
		 WHERE n.user_id = ? AND d.is_reached = 0
		 ORDER BY n.id DESC
		 LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]biz.UnreachedInAppNotification, 0)
	for rows.Next() {
		var it biz.UnreachedInAppNotification
		if err := rows.Scan(&it.NotificationID, &it.UserID, &it.JobID, &it.Title, &it.Summary, &it.Score, &it.Ticket, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *pushRepo) GetJobPushStats(ctx context.Context, jobIDs []string) ([]biz.JobPushStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT job_id, COUNT(*) AS pushed_count, SUM(CASE WHEN opened_at IS NOT NULL THEN 1 ELSE 0 END) AS opened_count
		FROM notification_open_tickets`
	var args []any
	if len(jobIDs) > 0 {
		placeholders := make([]string, len(jobIDs))
		for i, id := range jobIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += " WHERE job_id IN (" + strings.Join(placeholders, ",") + ")"
	}
	query += " GROUP BY job_id"

	rows, err := r.data.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]biz.JobPushStat, 0)
	for rows.Next() {
		var st biz.JobPushStat
		if err := rows.Scan(&st.JobID, &st.PushedCount, &st.OpenedCount); err != nil {
			return nil, err
		}
		if st.PushedCount > 0 {
			st.OpenRate = math.Round((float64(st.OpenedCount)/float64(st.PushedCount))*10000) / 100
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (r *pushRepo) CreatePushBatch(ctx context.Context, batch *biz.PushBatch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	channelsJSON, _ := json.Marshal(batch.Channels)
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO push_batches
		 (batch_id, job_id, mode, operator_name, status, target_users, success_users, delivery_count, reached_count, channels, filter_summary, started_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		batch.BatchID, batch.JobID, batch.Mode, batch.OperatorName, batch.Status,
		batch.TargetUsers, batch.SuccessUsers, batch.DeliveryCount, batch.ReachedCount,
		string(channelsJSON), batch.FilterSummary, batch.StartedAt,
	)
	return err
}

func (r *pushRepo) UpdatePushBatch(ctx context.Context, batch *biz.PushBatch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var finishedAt any
	if batch.FinishedAt != nil {
		finishedAt = *batch.FinishedAt
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`UPDATE push_batches
		 SET status = ?, target_users = ?, success_users = ?, delivery_count = ?, reached_count = ?, finished_at = ?
		 WHERE batch_id = ?`,
		batch.Status, batch.TargetUsers, batch.SuccessUsers, batch.DeliveryCount, batch.ReachedCount, finishedAt, batch.BatchID,
	)
	return err
}

func (r *pushRepo) LinkBatchTicket(ctx context.Context, batchID, ticket string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO push_batch_tickets (batch_id, ticket) VALUES (?, ?)`,
		batchID, ticket,
	)
	return err
}

func (r *pushRepo) ListJobPushBatches(ctx context.Context, jobID string, opt biz.ListOption) ([]biz.PushBatch, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.data.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM push_batches WHERE job_id = ?`,
		jobID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT b.batch_id, b.job_id, b.mode, b.operator_name, b.status,
		        b.target_users, b.success_users, b.delivery_count, b.reached_count,
		        b.channels, b.filter_summary, b.started_at, b.finished_at,
		        COALESCE(SUM(CASE WHEN t.opened_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS opened_users
		 FROM push_batches b
		 LEFT JOIN push_batch_tickets bt ON bt.batch_id = b.batch_id
		 LEFT JOIN notification_open_tickets t ON t.ticket = bt.ticket
		 WHERE b.job_id = ?
		 GROUP BY b.batch_id
		 ORDER BY b.started_at DESC, b.batch_id DESC
		 LIMIT ? OFFSET ?`,
		jobID, opt.Limit, opt.Offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.PushBatch, 0)
	for rows.Next() {
		var b biz.PushBatch
		var channelsRaw string
		var finished sql.NullTime
		if err := rows.Scan(
			&b.BatchID, &b.JobID, &b.Mode, &b.OperatorName, &b.Status,
			&b.TargetUsers, &b.SuccessUsers, &b.DeliveryCount, &b.ReachedCount,
			&channelsRaw, &b.FilterSummary, &b.StartedAt, &finished, &b.OpenedUsers,
		); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal([]byte(channelsRaw), &b.Channels)
		if finished.Valid {
			ft := finished.Time
			b.FinishedAt = &ft
		}
		if b.TargetUsers > 0 {
			b.OpenRate = math.Round((float64(b.OpenedUsers)/float64(b.TargetUsers))*10000) / 100
		}
		out = append(out, b)
	}
	return out, total, rows.Err()
}
