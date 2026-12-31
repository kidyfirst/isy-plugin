package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/atreus-go/atreus/log"
)

var (
	ErrJobNotFound = errors.New("job not found")
)

// JobRepo persists jobs and user feedback.
type JobRepo interface {
	CreateJob(ctx context.Context, job *Job) (*Job, error)
	UpdateJob(ctx context.Context, job *Job) (*Job, error)
	DeleteJob(ctx context.Context, jobID string) error
	GetJob(ctx context.Context, jobID string) (*Job, error)
	ListJobs(ctx context.Context, query, status, source string, opt ListOption) ([]*Job, int, error)
	SaveFeedback(ctx context.Context, userID, jobID, action, reason string) error
	GetFeedbackMap(ctx context.Context, userID string) (map[string]string, error)
}

// JobUsecase handles job CRUD, skill matching, daily digest, and user feedback.
type JobUsecase struct {
	repo      JobRepo
	skillRepo SkillRepo
	log       *log.Helper
}

// NewJobUsecase creates a JobUsecase.
func NewJobUsecase(repo JobRepo, skillRepo SkillRepo, logger log.Logger) *JobUsecase {
	return &JobUsecase{
		repo:      repo,
		skillRepo: skillRepo,
		log:       log.NewHelper(logger),
	}
}

func newJobID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "job_" + hex.EncodeToString(b)
}

func normalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		norm := strings.ToLower(strings.TrimSpace(t))
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	slices.Sort(out)
	return out
}

// CreateJob inserts a new job with normalized tags.
func (uc *JobUsecase) CreateJob(ctx context.Context, job *Job) (*Job, error) {
	now := time.Now().UTC()
	if job.JobID == "" {
		job.JobID = newJobID()
	}
	if job.Source == "" {
		job.Source = "manual"
	}
	if job.Status == "" {
		job.Status = "published"
	}
	job.Tags = normalizeTags(job.Tags)
	if job.PublishedAt.IsZero() {
		job.PublishedAt = now
	}
	job.CreatedAt = now
	job.UpdatedAt = now
	created, err := uc.repo.CreateJob(ctx, job)
	if err != nil {
		return nil, err
	}
	uc.log.WithContext(ctx).Infow("msg", "job created", "job_id", created.JobID, "company", created.Company)
	return created, nil
}

// UpdateJob updates fields on an existing job.
func (uc *JobUsecase) UpdateJob(ctx context.Context, job *Job) (*Job, error) {
	job.Tags = normalizeTags(job.Tags)
	job.UpdatedAt = time.Now().UTC()
	return uc.repo.UpdateJob(ctx, job)
}

// DeleteJob removes or archives a job.
func (uc *JobUsecase) DeleteJob(ctx context.Context, jobID string) error {
	return uc.repo.DeleteJob(ctx, jobID)
}

// GetJob returns a job by ID.
func (uc *JobUsecase) GetJob(ctx context.Context, jobID string) (*Job, error) {
	return uc.repo.GetJob(ctx, jobID)
}

// ListJobs returns paginated jobs for admin management.
func (uc *JobUsecase) ListJobs(ctx context.Context, query, status, source string, offset, limit int) ([]*Job, int, error) {
	return uc.repo.ListJobs(ctx, query, status, source, ResolveListOption(offset, limit))
}

// BatchImportJobs inserts multiple jobs sequentially and counts skipped entries.
func (uc *JobUsecase) BatchImportJobs(ctx context.Context, jobs []*Job) (int, int, error) {
	imported := 0
	skipped := 0
	for _, j := range jobs {
		if j == nil || strings.TrimSpace(j.Title) == "" || strings.TrimSpace(j.Company) == "" {
			skipped++
			continue
		}
		if _, err := uc.CreateJob(ctx, j); err != nil {
			skipped++
			continue
		}
		imported++
	}
	return imported, skipped, nil
}

// ListMatchedJobs scores published jobs against a user's skill profile.
func (uc *JobUsecase) ListMatchedJobs(ctx context.Context, userID, city string, remoteOnly bool, offset, limit int) ([]JobMatch, int, error) {
	profile, err := uc.skillRepo.ListProfile(ctx, userID, 30, "", "")
	if err != nil {
		return nil, 0, err
	}
	jobs, _, err := uc.repo.ListJobs(ctx, "", "published", "", ListOption{Offset: 0, Limit: 100})
	if err != nil {
		return nil, 0, err
	}
	feedbackMap, err := uc.repo.GetFeedbackMap(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	now := time.Now().UTC()
	matches := make([]JobMatch, 0, len(jobs))
	cityLower := strings.ToLower(strings.TrimSpace(city))

	for _, job := range jobs {
		if remoteOnly && !job.Remote {
			continue
		}
		if cityLower != "" && !strings.Contains(strings.ToLower(job.City), cityLower) {
			continue
		}
		m := ScoreJobMatch(profile, job, now)
		m.UserID = userID
		if action, ok := feedbackMap[job.JobID]; ok {
			m.FeedbackAction = action
		}
		matches = append(matches, m)
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return matches[i].Job.PublishedAt.After(matches[j].Job.PublishedAt)
		}
		return matches[i].Score > matches[j].Score
	})

	total := len(matches)
	opt := ResolveListOption(offset, limit)
	if opt.Offset >= total {
		return []JobMatch{}, total, nil
	}
	end := opt.Offset + opt.Limit
	if end > total {
		end = total
	}
	return matches[opt.Offset:end], total, nil
}

// SubmitFeedback records user actions on a job posting.
func (uc *JobUsecase) SubmitFeedback(ctx context.Context, userID, jobID, action, reason string) error {
	return uc.repo.SaveFeedback(ctx, userID, jobID, action, reason)
}
