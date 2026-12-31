package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// Push task lifecycle states and modes.
const (
	AutoPushStatusIdle      = "idle"
	AutoPushStatusMatching  = "matching"
	AutoPushStatusPushing   = "pushing"
	AutoPushStatusCompleted = "completed"
	AutoPushStatusFailed    = "failed"

	PushTaskModeAuto   = "auto"
	PushTaskModeManual = "manual"

	DefaultAutoPushMinScore = 90.0
)

var (
	ErrAutoPushTaskActive  = errors.New("已有推送任务正在进行中或待确认，请先完成当前任务")
	ErrAutoPushTaskRunning = errors.New("推送任务仍在执行中，完成后才可确认关闭")
)

// AutoPushTask tracks the singleton background push task state shared by
// both auto-push and manual batch push.
type AutoPushTask struct {
	TaskID         string
	JobID          string
	JobTitle       string
	JobCompany     string
	Mode           string
	OperatorName   string
	Status         string
	MinScore       float64
	MatchedUsers   int
	ProcessedUsers int
	SuccessUsers   int
	DeliveryCount  int
	ReachedCount   int
	Channels       []string
	Message        string
	StartedAt      time.Time
	FinishedAt     *time.Time
}

func (t *AutoPushTask) clone() *AutoPushTask {
	if t == nil {
		return nil
	}
	cp := *t
	if t.Channels != nil {
		cp.Channels = append([]string(nil), t.Channels...)
	}
	if t.FinishedAt != nil {
		ft := *t.FinishedAt
		cp.FinishedAt = &ft
	}
	return &cp
}

func newAutoPushTaskID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "push_" + hex.EncodeToString(b)
}

func formatActiveTaskError(t *AutoPushTask) error {
	op := t.OperatorName
	if op == "" {
		op = "其他管理员"
	}
	if t.Status == AutoPushStatusCompleted {
		return fmt.Errorf("%s 刚刚完成了「%s」的推送（共 %d 位用户），请先确认后再推送其他职位", op, t.JobTitle, t.MatchedUsers)
	}
	if t.Status == AutoPushStatusFailed {
		return fmt.Errorf("%s 发起的「%s」推送已失败，请先确认关闭后再推送其他职位", op, t.JobTitle)
	}
	if t.MatchedUsers > 0 {
		return fmt.Errorf("%s 正在推送该职位「%s」给 %d 位用户", op, t.JobTitle, t.MatchedUsers)
	}
	return fmt.Errorf("%s 正在匹配并推送「%s」", op, t.JobTitle)
}

// StartAutoPushJob starts a singleton background task that matches users scoring >= minScore
// (default 90) against the target job and pushes to them on all registered channels.
func (uc *PushUsecase) StartAutoPushJob(ctx context.Context, jobID string, minScore float64, operatorName string) (*AutoPushTask, error) {
	if minScore <= 0 {
		minScore = DefaultAutoPushMinScore
	}

	job, err := uc.jobUC.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	uc.autoPushMu.Lock()
	if uc.autoPushTask != nil {
		err := formatActiveTaskError(uc.autoPushTask)
		uc.autoPushMu.Unlock()
		return nil, err
	}
	now := time.Now().UTC()
	channels := uc.registry.Types()
	task := &AutoPushTask{
		TaskID:       newAutoPushTaskID(),
		JobID:        job.JobID,
		JobTitle:     job.Title,
		JobCompany:   job.Company,
		Mode:         PushTaskModeAuto,
		OperatorName: operatorName,
		Status:       AutoPushStatusMatching,
		MinScore:     minScore,
		Channels:     channels,
		Message:      fmt.Sprintf("匹配中...（目标匹配度 ≥ %.0f%%）", minScore),
		StartedAt:    now,
	}
	uc.autoPushTask = task
	snapshot := task.clone()
	uc.autoPushMu.Unlock()

	_ = uc.repo.CreatePushBatch(ctx, &PushBatch{
		BatchID:       snapshot.TaskID,
		JobID:         job.JobID,
		Mode:          PushTaskModeAuto,
		OperatorName:  operatorName,
		Status:        AutoPushStatusMatching,
		Channels:      channels,
		FilterSummary: fmt.Sprintf("自动匹配 ≥ %.0f%%", minScore),
		StartedAt:     now,
	})

	go uc.runAutoPushTask(snapshot.TaskID, job, minScore, channels)
	return snapshot, nil
}

// StartManualPushJob starts a singleton background task for a manual filtered batch push.
func (uc *PushUsecase) StartManualPushJob(ctx context.Context, jobID string, filters []SkillLevelFilter, userIDs []string, operatorName string) (*AutoPushTask, error) {
	job, err := uc.jobUC.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	uc.autoPushMu.Lock()
	if uc.autoPushTask != nil {
		err := formatActiveTaskError(uc.autoPushTask)
		uc.autoPushMu.Unlock()
		return nil, err
	}
	now := time.Now().UTC()
	channels := uc.registry.Types()
	task := &AutoPushTask{
		TaskID:       newAutoPushTaskID(),
		JobID:        job.JobID,
		JobTitle:     job.Title,
		JobCompany:   job.Company,
		Mode:         PushTaskModeManual,
		OperatorName: operatorName,
		Status:       AutoPushStatusMatching,
		Channels:     channels,
		Message:      "正在锁定目标用户列表...",
		StartedAt:    now,
	}
	uc.autoPushTask = task
	snapshot := task.clone()
	uc.autoPushMu.Unlock()

	filterSummary := "全部用户"
	if len(filters) > 0 {
		parts := ""
		for i, f := range filters {
			if i > 0 {
				parts += " & "
			}
			parts += fmt.Sprintf("%s:%s", f.Keyword, f.Level)
		}
		filterSummary = parts
	}
	_ = uc.repo.CreatePushBatch(ctx, &PushBatch{
		BatchID:       snapshot.TaskID,
		JobID:         job.JobID,
		Mode:          PushTaskModeManual,
		OperatorName:  operatorName,
		Status:        AutoPushStatusMatching,
		Channels:      channels,
		FilterSummary: filterSummary,
		StartedAt:     now,
	})

	go uc.runManualPushTask(snapshot.TaskID, job, filters, userIDs, channels)
	return snapshot, nil
}

// GetAutoPushTask returns the current active or unacknowledged push task, if any.
func (uc *PushUsecase) GetAutoPushTask() *AutoPushTask {
	uc.autoPushMu.Lock()
	defer uc.autoPushMu.Unlock()
	return uc.autoPushTask.clone()
}

// AckAutoPushTask dismisses a completed or failed push task so new tasks can run.
func (uc *PushUsecase) AckAutoPushTask(taskID string) (*AutoPushTask, error) {
	uc.autoPushMu.Lock()
	defer uc.autoPushMu.Unlock()
	if uc.autoPushTask == nil {
		return nil, nil
	}
	if uc.autoPushTask.Status == AutoPushStatusMatching || uc.autoPushTask.Status == AutoPushStatusPushing {
		return nil, ErrAutoPushTaskRunning
	}
	if taskID != "" && uc.autoPushTask.TaskID != taskID {
		return uc.autoPushTask.clone(), nil
	}
	uc.autoPushTask = nil
	return nil, nil
}

func (uc *PushUsecase) updateAutoPushTask(taskID string, fn func(t *AutoPushTask)) {
	uc.autoPushMu.Lock()
	defer uc.autoPushMu.Unlock()
	if uc.autoPushTask == nil || uc.autoPushTask.TaskID != taskID {
		return
	}
	fn(uc.autoPushTask)
}

type pushTarget struct {
	userID string
	score  float64
}

func (uc *PushUsecase) runAutoPushTask(taskID string, job *Job, minScore float64, channels []string) {
	ctx := context.Background()
	now := time.Now().UTC()
	targets := make([]pushTarget, 0)

	const pageSize = 100
	for offset := 0; offset < 10000; offset += pageSize {
		users, total, err := uc.skillUC.FilterUsersBySkills(ctx, nil, offset, pageSize)
		if err != nil {
			uc.failAutoPushTask(taskID, fmt.Sprintf("匹配用户失败：%v", err))
			return
		}
		for _, u := range users {
			profile, err := uc.skillUC.GetProfile(ctx, u.UserID, 30, "", "")
			if err != nil {
				uc.log.WithContext(ctx).Warnw("msg", "skip user profile on auto push", "user_id", u.UserID, "err", err)
				continue
			}
			m := ScoreJobMatch(profile, job, now)
			if m.Score >= minScore {
				targets = append(targets, pushTarget{userID: u.UserID, score: m.Score})
			}
		}
		if offset+len(users) >= total || len(users) == 0 {
			break
		}
	}

	uc.runDeliveriesForTargets(ctx, taskID, job, targets, channels, fmt.Sprintf("未匹配到满足 ≥ %.0f%% 的用户", minScore))
}

func (uc *PushUsecase) runManualPushTask(taskID string, job *Job, filters []SkillLevelFilter, userIDs []string, channels []string) {
	ctx := context.Background()
	seen := make(map[string]struct{})
	targets := make([]pushTarget, 0)
	addTarget := func(uid string) {
		if uid == "" {
			return
		}
		if _, ok := seen[uid]; ok {
			return
		}
		seen[uid] = struct{}{}
		targets = append(targets, pushTarget{userID: uid, score: 100})
	}

	if len(userIDs) > 0 {
		for _, uid := range userIDs {
			addTarget(uid)
		}
	} else {
		const pageSize = 100
		for offset := 0; offset < 10000; offset += pageSize {
			matched, total, err := uc.skillUC.FilterUsersBySkills(ctx, filters, offset, pageSize)
			if err != nil {
				uc.failAutoPushTask(taskID, fmt.Sprintf("筛选目标用户失败：%v", err))
				return
			}
			for _, u := range matched {
				addTarget(u.UserID)
			}
			if offset+len(matched) >= total || len(matched) == 0 {
				break
			}
		}
	}

	uc.runDeliveriesForTargets(ctx, taskID, job, targets, channels, "当前筛选条件下无匹配用户")
}

func (uc *PushUsecase) runDeliveriesForTargets(ctx context.Context, taskID string, job *Job, targets []pushTarget, channels []string, emptyMsg string) {
	matchedTotal := len(targets)
	uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
		t.MatchedUsers = matchedTotal
		t.Status = AutoPushStatusPushing
		if matchedTotal == 0 {
			t.Message = emptyMsg
		} else {
			t.Message = fmt.Sprintf("已匹配 %d 位用户，推送用户 0/%d", matchedTotal, matchedTotal)
		}
	})

	processed := 0
	success := 0
	deliveryCount := 0
	reachedCount := 0

	for _, tgt := range targets {
		pref, err := uc.GetPreference(ctx, tgt.userID)
		if err != nil {
			processed++
			uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
				t.ProcessedUsers = processed
				t.Message = fmt.Sprintf("推送用户 %d/%d", processed, matchedTotal)
			})
			continue
		}
		targetByChannel := make(map[string]string, len(pref.Channels))
		for _, ch := range pref.Channels {
			targetByChannel[ch.ChannelType] = ch.Target
		}

		msg := &NotificationMessage{
			UserID:    tgt.userID,
			JobID:     job.JobID,
			Title:     job.Title,
			Summary:   job.Company,
			URL:       job.URL,
			Score:     tgt.score,
			CreatedAt: time.Now().UTC(),
		}
		notifID, err := uc.repo.CreateNotification(ctx, msg)
		if err != nil {
			processed++
			uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
				t.ProcessedUsers = processed
				t.Message = fmt.Sprintf("推送用户 %d/%d", processed, matchedTotal)
			})
			continue
		}
		msg.NotificationID = notifID

		ticket := newOpenTicket()
		if err := uc.repo.CreateOpenTicket(ctx, notifID, tgt.userID, job.JobID, ticket); err != nil {
			uc.log.WithContext(ctx).Warnw("msg", "create open ticket failed", "notification_id", notifID, "err", err)
		} else {
			msg.URL = BuildJobDetailURL(ticket)
			_ = uc.repo.LinkBatchTicket(ctx, taskID, ticket)
		}

		userOK := false
		for _, chType := range channels {
			chTarget := targetByChannel[chType]
			chMsg := *msg
			chMsg.Target = chTarget
			d := NotificationDelivery{
				NotificationID: notifID,
				UserID:         tgt.userID,
				ChannelType:    chType,
				Target:         chTarget,
				Status:         DeliveryStatusPending,
				IsReached:      false,
				AttemptCount:   1,
				UpdatedAt:      time.Now().UTC(),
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
				reachedCount++
			}
			if d.IsReached || d.Status == DeliveryStatusPending {
				userOK = true
			}
			if _, err := uc.repo.SaveDelivery(ctx, &d); err != nil {
				uc.log.WithContext(ctx).Warnw("msg", "save push delivery failed", "user_id", tgt.userID, "channel", chType, "err", err)
			}
			deliveryCount++
		}

		processed++
		if userOK {
			success++
		}
		uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
			t.ProcessedUsers = processed
			t.SuccessUsers = success
			t.DeliveryCount = deliveryCount
			t.ReachedCount = reachedCount
			t.Message = fmt.Sprintf("推送用户 %d/%d", processed, matchedTotal)
		})
	}

	finished := time.Now().UTC()
	uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
		t.Status = AutoPushStatusCompleted
		t.ProcessedUsers = processed
		t.SuccessUsers = success
		t.DeliveryCount = deliveryCount
		t.ReachedCount = reachedCount
		t.FinishedAt = &finished
		t.Message = fmt.Sprintf("推送完成：共推送 %d 位用户，成功 %d 位", matchedTotal, success)
	})
	_ = uc.repo.UpdatePushBatch(ctx, &PushBatch{
		BatchID:       taskID,
		Status:        AutoPushStatusCompleted,
		TargetUsers:   matchedTotal,
		SuccessUsers:  success,
		DeliveryCount: deliveryCount,
		ReachedCount:  reachedCount,
		FinishedAt:    &finished,
	})
	uc.log.WithContext(ctx).Infow(
		"msg", "push task completed",
		"task_id", taskID,
		"job_id", job.JobID,
		"matched", matchedTotal,
		"success", success,
		"deliveries", deliveryCount,
	)
}

func (uc *PushUsecase) failAutoPushTask(taskID, msg string) {
	finished := time.Now().UTC()
	uc.updateAutoPushTask(taskID, func(t *AutoPushTask) {
		t.Status = AutoPushStatusFailed
		t.FinishedAt = &finished
		t.Message = msg
	})
	_ = uc.repo.UpdatePushBatch(context.Background(), &PushBatch{
		BatchID:    taskID,
		Status:     AutoPushStatusFailed,
		FinishedAt: &finished,
	})
}
