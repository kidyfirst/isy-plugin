package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/atreus-go/atreus/log"
)

// PushChannelConfig defines one configured delivery channel for a user.
type PushChannelConfig struct {
	ChannelType string
	Target      string
	Enabled     bool
	MinScore    float64
}

// Preference holds a user's matching filters and enabled notification channels.
type Preference struct {
	UserID     string
	Cities     []string
	MinSalaryK int
	RemoteOnly bool
	DailyLimit int
	QuietHours string
	Channels   []PushChannelConfig
	UpdatedAt  time.Time
}

// NotificationDelivery records per-channel delivery and reach status.
type NotificationDelivery struct {
	ID             int64
	NotificationID int64
	UserID         string
	ChannelType    string
	Target         string
	Status         string
	IsReached      bool
	AttemptCount   int
	ExternalMsgID  string
	LastError      string
	ReachedAt      *time.Time
	UpdatedAt      time.Time
}

// OpenTicket binds a pushed notification to a specific user and job for open-rate tracking.
type OpenTicket struct {
	Ticket         string
	NotificationID int64
	UserID         string
	JobID          string
	OpenedAt       *time.Time
	CreatedAt      time.Time
}

// UnreachedInAppNotification represents an undelivered in_app pushed job notification.
type UnreachedInAppNotification struct {
	NotificationID int64
	UserID         string
	JobID          string
	Title          string
	Summary        string
	Score          float64
	Ticket         string
	CreatedAt      time.Time
}

// JobPushStat aggregates push count and deduplicated open count for one job.
type JobPushStat struct {
	JobID       string
	PushedCount int
	OpenedCount int
	OpenRate    float64
}

// PushBatch records a single auto or manual push run and its effect metrics.
type PushBatch struct {
	BatchID       string
	JobID         string
	Mode          string
	OperatorName  string
	Status        string
	TargetUsers   int
	SuccessUsers  int
	OpenedUsers   int
	DeliveryCount int
	ReachedCount  int
	OpenRate      float64
	Channels      []string
	FilterSummary string
	StartedAt     time.Time
	FinishedAt    *time.Time
}

// PushRepo persists preferences, notifications, open tickets, push batches, and per-channel delivery states.
type PushRepo interface {
	GetPreference(ctx context.Context, userID string) (*Preference, error)
	SavePreference(ctx context.Context, pref *Preference) (*Preference, error)
	CreateNotification(ctx context.Context, msg *NotificationMessage) (int64, error)
	SaveDelivery(ctx context.Context, d *NotificationDelivery) (*NotificationDelivery, error)
	ListDeliveries(ctx context.Context, userID, channelType string, opt ListOption) ([]NotificationDelivery, int, error)
	MarkInAppReached(ctx context.Context, userID string) (int, error)
	CreateOpenTicket(ctx context.Context, notificationID int64, userID, jobID, ticket string) error
	GetOpenTicket(ctx context.Context, ticket string) (*OpenTicket, error)
	MarkTicketOpened(ctx context.Context, ticket string, openedAt time.Time) (bool, error)
	ListUnreachedInAppNotifications(ctx context.Context, userID string, limit int) ([]UnreachedInAppNotification, error)
	GetJobPushStats(ctx context.Context, jobIDs []string) ([]JobPushStat, error)
	CreatePushBatch(ctx context.Context, batch *PushBatch) error
	UpdatePushBatch(ctx context.Context, batch *PushBatch) error
	LinkBatchTicket(ctx context.Context, batchID, ticket string) error
	ListJobPushBatches(ctx context.Context, jobID string, opt ListOption) ([]PushBatch, int, error)
}

func newOpenTicket() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "tkt_" + hex.EncodeToString(b)
}

// BuildJobDetailURL builds the ticketed job detail URL shown inside notifications.
func BuildJobDetailURL(ticket string) string {
	base := strings.TrimRight(os.Getenv("ISY_ADMIN_WEB_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:3000"
	}
	return base + "/job-view?ticket=" + ticket
}

// PushUsecase coordinates preference management, strategy dispatch, and reach tracking.
type PushUsecase struct {
	repo         PushRepo
	jobUC        *JobUsecase
	skillUC      *SkillUsecase
	registry     *NotifierRegistry
	log          *log.Helper
	autoPushMu   sync.Mutex
	autoPushTask *AutoPushTask
}

// NewPushUsecase creates a PushUsecase.
func NewPushUsecase(repo PushRepo, jobUC *JobUsecase, skillUC *SkillUsecase, registry *NotifierRegistry, logger log.Logger) *PushUsecase {
	return &PushUsecase{
		repo:     repo,
		jobUC:    jobUC,
		skillUC:  skillUC,
		registry: registry,
		log:      log.NewHelper(logger),
	}
}

// GetPreference returns the user's preference or default in_app configuration.
func (uc *PushUsecase) GetPreference(ctx context.Context, userID string) (*Preference, error) {
	pref, err := uc.repo.GetPreference(ctx, userID)
	if err != nil {
		return nil, err
	}
	if pref == nil {
		return &Preference{
			UserID:     userID,
			DailyLimit: 3,
			Channels: []PushChannelConfig{
				{ChannelType: "in_app", Enabled: true, MinScore: 0},
			},
			UpdatedAt: time.Now().UTC(),
		}, nil
	}
	return pref, nil
}

// UpdatePreference validates and saves a user's preference.
func (uc *PushUsecase) UpdatePreference(ctx context.Context, pref *Preference) (*Preference, error) {
	if pref.DailyLimit <= 0 {
		pref.DailyLimit = 3
	}
	pref.UpdatedAt = time.Now().UTC()
	return uc.repo.SavePreference(ctx, pref)
}

// TestChannel verifies connectivity for a registered notifier strategy.
func (uc *PushUsecase) TestChannel(ctx context.Context, userID, channelType, target string) (*DeliveryResult, error) {
	msg := &NotificationMessage{
		UserID:    userID,
		Target:    target,
		Title:     "渠道连通性测试",
		Summary:   "it's you~ (isy) 推送渠道测试消息",
		Score:     100,
		CreatedAt: time.Now().UTC(),
	}
	return uc.registry.Dispatch(ctx, channelType, msg)
}

// TriggerPush computes top matches for a user and dispatches to all enabled channels.
func (uc *PushUsecase) TriggerPush(ctx context.Context, userID string, dryRun bool) (int, int, []NotificationDelivery, error) {
	pref, err := uc.GetPreference(ctx, userID)
	if err != nil {
		return 0, 0, nil, err
	}
	matches, _, err := uc.jobUC.ListMatchedJobs(ctx, userID, "", pref.RemoteOnly, 0, pref.DailyLimit)
	if err != nil {
		return 0, 0, nil, err
	}

	deliveries := make([]NotificationDelivery, 0)
	reached := 0

	for _, match := range matches {
		if match.Job == nil {
			continue
		}
		msg := &NotificationMessage{
			UserID:    userID,
			JobID:     match.Job.JobID,
			Title:     match.Job.Title,
			Summary:   match.Job.Company,
			URL:       match.Job.URL,
			Score:     match.Score,
			CreatedAt: time.Now().UTC(),
		}
		if !dryRun {
			notifID, err := uc.repo.CreateNotification(ctx, msg)
			if err != nil {
				return 0, 0, nil, err
			}
			msg.NotificationID = notifID
		}

		for _, ch := range pref.Channels {
			if !ch.Enabled || match.Score < ch.MinScore {
				continue
			}
			d := NotificationDelivery{
				NotificationID: msg.NotificationID,
				UserID:         userID,
				ChannelType:    ch.ChannelType,
				Target:         ch.Target,
				Status:         DeliveryStatusPending,
				IsReached:      false,
				UpdatedAt:      time.Now().UTC(),
			}
			if !dryRun {
				chMsg := *msg
				chMsg.Target = ch.Target
				res, sendErr := uc.registry.Dispatch(ctx, ch.ChannelType, &chMsg)
				d.AttemptCount = 1
				if res != nil {
					d.Status = res.Status
					d.IsReached = res.IsReached
					d.ExternalMsgID = res.ExternalMsgID
					d.LastError = res.LastError
					d.ReachedAt = res.ReachedAt
				}
				if sendErr != nil {
					d.Status = DeliveryStatusFailed
					d.IsReached = false
					d.LastError = sendErr.Error()
				}
				if d.IsReached {
					reached++
				}
				saved, err := uc.repo.SaveDelivery(ctx, &d)
				if err != nil {
					return 0, 0, nil, err
				}
				d = *saved
			}
			deliveries = append(deliveries, d)
		}
	}

	return len(matches), reached, deliveries, nil
}

// ListDeliveries returns delivery reach records for a user.
func (uc *PushUsecase) ListDeliveries(ctx context.Context, userID, channelType string, offset, limit int) ([]NotificationDelivery, int, error) {
	return uc.repo.ListDeliveries(ctx, userID, channelType, ResolveListOption(offset, limit))
}

// AckInApp marks pending in_app notifications as reached when pulled by the plugin.
func (uc *PushUsecase) AckInApp(ctx context.Context, userID string) (int, error) {
	return uc.repo.MarkInAppReached(ctx, userID)
}

// ListUnreachedInAppNotifications returns in_app notifications not yet shown to the user.
func (uc *PushUsecase) ListUnreachedInAppNotifications(ctx context.Context, userID string, limit int) ([]UnreachedInAppNotification, error) {
	if limit <= 0 {
		limit = 3
	}
	return uc.repo.ListUnreachedInAppNotifications(ctx, userID, limit)
}

// OpenJobResult captures the validated job detail and whether this open was counted for the first time.
type OpenJobResult struct {
	Valid     bool
	FirstOpen bool
	Reason    string
	Job       *Job
	OpenedAt  *time.Time
}

// OpenJobByTicket verifies a ticket matches both notification user_id and job_id,
// records its first open timestamp idempotently, and returns the job detail.
func (uc *PushUsecase) OpenJobByTicket(ctx context.Context, ticket string) (*OpenJobResult, error) {
	trimmed := strings.TrimSpace(ticket)
	if trimmed == "" {
		return &OpenJobResult{Valid: false, Reason: "缺少有效票据"}, nil
	}
	tkt, err := uc.repo.GetOpenTicket(ctx, trimmed)
	if err != nil {
		return nil, err
	}
	if tkt == nil {
		return &OpenJobResult{Valid: false, Reason: "票据无效或与用户/职位不匹配"}, nil
	}
	job, err := uc.jobUC.GetJob(ctx, tkt.JobID)
	if err != nil || job == nil {
		return &OpenJobResult{Valid: false, Reason: "对应职位不存在或已删除"}, nil
	}

	now := time.Now().UTC()
	firstOpen, err := uc.repo.MarkTicketOpened(ctx, tkt.Ticket, now)
	if err != nil {
		return nil, err
	}
	openedAt := tkt.OpenedAt
	if firstOpen {
		openedAt = &now
	}
	return &OpenJobResult{
		Valid:     true,
		FirstOpen: firstOpen,
		Job:       job,
		OpenedAt:  openedAt,
	}, nil
}

// GetJobPushStats returns deduplicated push/open counts and open rates per job.
func (uc *PushUsecase) GetJobPushStats(ctx context.Context, jobIDs []string) ([]JobPushStat, error) {
	return uc.repo.GetJobPushStats(ctx, jobIDs)
}

// ListJobPushBatches returns historical push batches and effect metrics for one job.
func (uc *PushUsecase) ListJobPushBatches(ctx context.Context, jobID string, offset, limit int) ([]PushBatch, int, error) {
	return uc.repo.ListJobPushBatches(ctx, jobID, ResolveListOption(offset, limit))
}

// BatchPushResult summarizes a manual admin batch push across all registered channels.
type BatchPushResult struct {
	TargetUserCount   int
	NotificationCount int
	DeliveryCount     int
	ReachedCount      int
	Channels          []string
	Deliveries        []NotificationDelivery
}

// BatchPushJob sends a specific job to matching users (or explicit userIDs) once on every registered channel.
func (uc *PushUsecase) BatchPushJob(ctx context.Context, jobID string, filters []SkillLevelFilter, userIDs []string) (*BatchPushResult, error) {
	job, err := uc.jobUC.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	targetSet := make(map[string]struct{})
	targets := make([]string, 0)
	addTarget := func(uid string) {
		if uid == "" {
			return
		}
		if _, ok := targetSet[uid]; ok {
			return
		}
		targetSet[uid] = struct{}{}
		targets = append(targets, uid)
	}

	if len(userIDs) > 0 {
		for _, uid := range userIDs {
			addTarget(uid)
		}
	} else {
		// Resolve ALL users matching the filters (up to 10000 in pages of 100).
		const pageSize = 100
		for offset := 0; offset < 10000; offset += pageSize {
			matched, total, err := uc.skillUC.FilterUsersBySkills(ctx, filters, offset, pageSize)
			if err != nil {
				return nil, err
			}
			for _, u := range matched {
				addTarget(u.UserID)
			}
			if offset+len(matched) >= total || len(matched) == 0 {
				break
			}
		}
	}

	channels := uc.registry.Types()
	res := &BatchPushResult{
		TargetUserCount: len(targets),
		Channels:        channels,
		Deliveries:      make([]NotificationDelivery, 0, len(targets)*len(channels)),
	}

	now := time.Now().UTC()
	for _, userID := range targets {
		pref, err := uc.GetPreference(ctx, userID)
		if err != nil {
			return nil, err
		}
		targetByChannel := make(map[string]string, len(pref.Channels))
		for _, ch := range pref.Channels {
			targetByChannel[ch.ChannelType] = ch.Target
		}

		msg := &NotificationMessage{
			UserID:    userID,
			JobID:     job.JobID,
			Title:     job.Title,
			Summary:   job.Company,
			URL:       job.URL,
			Score:     100,
			CreatedAt: now,
		}
		notifID, err := uc.repo.CreateNotification(ctx, msg)
		if err != nil {
			return nil, err
		}
		msg.NotificationID = notifID
		res.NotificationCount++

		for _, chType := range channels {
			chTarget := targetByChannel[chType]
			chMsg := *msg
			chMsg.Target = chTarget

			d := NotificationDelivery{
				NotificationID: notifID,
				UserID:         userID,
				ChannelType:    chType,
				Target:         chTarget,
				Status:         DeliveryStatusPending,
				IsReached:      false,
				AttemptCount:   1,
				UpdatedAt:      now,
			}

			sendRes, sendErr := uc.registry.Dispatch(ctx, chType, &chMsg)
			if sendRes != nil {
				d.Status = sendRes.Status
				d.IsReached = sendRes.IsReached
				d.ExternalMsgID = sendRes.ExternalMsgID
				d.LastError = sendRes.LastError
				d.ReachedAt = sendRes.ReachedAt
			}
			if sendErr != nil {
				if d.Status == "" || d.Status == DeliveryStatusPending {
					d.Status = DeliveryStatusFailed
				}
				d.IsReached = false
				d.LastError = sendErr.Error()
			}
			if d.IsReached {
				res.ReachedCount++
			}
			saved, err := uc.repo.SaveDelivery(ctx, &d)
			if err != nil {
				return nil, err
			}
			res.DeliveryCount++
			res.Deliveries = append(res.Deliveries, *saved)
		}
	}

	uc.log.WithContext(ctx).Infow(
		"msg", "batch job push completed",
		"job_id", jobID,
		"users", res.TargetUserCount,
		"deliveries", res.DeliveryCount,
		"reached", res.ReachedCount,
	)
	return res, nil
}
