package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/atreus-go/app/isy/internal/biz"
)

type jobRepo struct {
	data *Data
}

// NewJobRepo returns a biz.JobRepo implementation backed by SQLite.
func NewJobRepo(data *Data) biz.JobRepo {
	return &jobRepo{data: data}
}

func (r *jobRepo) CreateJob(ctx context.Context, job *biz.Job) (*biz.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tagsJSON, _ := json.Marshal(job.Tags)
	if _, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO jobs (job_id, source, external_id, title, company, city, remote, salary_min_k, salary_max_k, url, description, tags, status, published_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		job.JobID, job.Source, job.ExternalID, job.Title, job.Company, job.City, job.Remote,
		job.SalaryMinK, job.SalaryMaxK, job.URL, job.Description, string(tagsJSON),
		job.Status, job.PublishedAt, job.CreatedAt, job.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return r.GetJob(ctx, job.JobID)
}

func (r *jobRepo) UpdateJob(ctx context.Context, job *biz.Job) (*biz.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tagsJSON, _ := json.Marshal(job.Tags)
	res, err := r.data.db.ExecContext(
		ctx,
		`UPDATE jobs SET title=?, company=?, city=?, remote=?, salary_min_k=?, salary_max_k=?, url=?, description=?, tags=?, status=?, updated_at=?
		 WHERE job_id=?`,
		job.Title, job.Company, job.City, job.Remote, job.SalaryMinK, job.SalaryMaxK,
		job.URL, job.Description, string(tagsJSON), job.Status, job.UpdatedAt, job.JobID,
	)
	if err != nil {
		return nil, err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return nil, biz.ErrJobNotFound
	}
	return r.GetJob(ctx, job.JobID)
}

func (r *jobRepo) DeleteJob(ctx context.Context, jobID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	res, err := r.data.db.ExecContext(ctx, `DELETE FROM jobs WHERE job_id = ?`, jobID)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return biz.ErrJobNotFound
	}
	return nil
}

func (r *jobRepo) GetJob(ctx context.Context, jobID string) (*biz.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var j biz.Job
	var tagsRaw string
	err := r.data.db.QueryRowContext(
		ctx,
		`SELECT job_id, source, external_id, title, company, city, remote, salary_min_k, salary_max_k, url, description, tags, status, published_at, created_at, updated_at
		 FROM jobs WHERE job_id = ?`,
		jobID,
	).Scan(&j.JobID, &j.Source, &j.ExternalID, &j.Title, &j.Company, &j.City, &j.Remote, &j.SalaryMinK, &j.SalaryMaxK, &j.URL, &j.Description, &tagsRaw, &j.Status, &j.PublishedAt, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, biz.ErrJobNotFound
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(tagsRaw), &j.Tags)
	return &j, nil
}

func (r *jobRepo) ListJobs(ctx context.Context, query, status, source string, opt biz.ListOption) ([]*biz.Job, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	where := "WHERE 1=1"
	args := make([]any, 0, 6)
	if status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	if source != "" {
		where += " AND source = ?"
		args = append(args, source)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		pattern := "%" + q + "%"
		where += " AND (LOWER(title) LIKE ? OR LOWER(company) LIKE ?)"
		args = append(args, pattern, pattern)
	}

	var total int
	if err := r.data.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM jobs "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any(nil), args...), opt.Limit, opt.Offset)
	rows, err := r.data.db.QueryContext(
		ctx,
		"SELECT job_id, source, external_id, title, company, city, remote, salary_min_k, salary_max_k, url, description, tags, status, published_at, created_at, updated_at FROM jobs "+where+" ORDER BY published_at DESC, job_id ASC LIMIT ? OFFSET ?",
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]*biz.Job, 0)
	for rows.Next() {
		var j biz.Job
		var tagsRaw string
		if err := rows.Scan(&j.JobID, &j.Source, &j.ExternalID, &j.Title, &j.Company, &j.City, &j.Remote, &j.SalaryMinK, &j.SalaryMaxK, &j.URL, &j.Description, &tagsRaw, &j.Status, &j.PublishedAt, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal([]byte(tagsRaw), &j.Tags)
		out = append(out, &j)
	}
	return out, total, rows.Err()
}

func (r *jobRepo) SaveFeedback(ctx context.Context, userID, jobID, action, reason string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO job_matches (user_id, job_id, feedback_action, feedback_reason)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (user_id, job_id) DO UPDATE SET
		 feedback_action = excluded.feedback_action, feedback_reason = excluded.feedback_reason`,
		userID, jobID, action, reason,
	)
	return err
}

func (r *jobRepo) GetFeedbackMap(ctx context.Context, userID string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT job_id, feedback_action FROM job_matches WHERE user_id = ? AND feedback_action != ''`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var jobID, action string
		if err := rows.Scan(&jobID, &action); err != nil {
			return nil, err
		}
		out[jobID] = action
	}
	return out, rows.Err()
}
