package service

import (
	"context"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/atreus/middleware/auth"
	pushv1 "github.com/atreus-go/idl/push/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PushService implements push.v1.PushServiceServer.
type PushService struct {
	pushv1.UnimplementedPushServiceServer
	uc *biz.PushUsecase
}

// NewPushService creates a PushService.
func NewPushService(uc *biz.PushUsecase) *PushService {
	return &PushService{uc: uc}
}

func convertPreferenceReply(in *biz.Preference) *pushv1.Preference {
	channels := make([]*pushv1.PushChannelConfig, 0, len(in.Channels))
	for _, ch := range in.Channels {
		channels = append(channels, &pushv1.PushChannelConfig{
			ChannelType: ch.ChannelType,
			Target:      ch.Target,
			Enabled:     ch.Enabled,
			MinScore:    ch.MinScore,
		})
	}
	return &pushv1.Preference{
		UserId:     in.UserID,
		Cities:     in.Cities,
		MinSalaryK: int32(in.MinSalaryK),
		RemoteOnly: in.RemoteOnly,
		DailyLimit: int32(in.DailyLimit),
		QuietHours: in.QuietHours,
		Channels:   channels,
		UpdatedAt:  timestamppb.New(in.UpdatedAt),
	}
}

func convertDeliveryReply(in biz.NotificationDelivery) *pushv1.NotificationDelivery {
	out := &pushv1.NotificationDelivery{
		Id:             in.ID,
		NotificationId: in.NotificationID,
		ChannelType:    in.ChannelType,
		Target:         in.Target,
		Status:         in.Status,
		IsReached:      in.IsReached,
		AttemptCount:   int32(in.AttemptCount),
		ExternalMsgId:  in.ExternalMsgID,
		LastError:      in.LastError,
	}
	if in.ReachedAt != nil {
		out.ReachedAt = timestamppb.New(*in.ReachedAt)
	}
	return out
}

func (s *PushService) GetPreference(ctx context.Context, _ *pushv1.GetPreferenceRequest) (*pushv1.Preference, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, pushv1.ErrorChannelNotSupported("missing authenticated user")
	}
	pref, err := s.uc.GetPreference(ctx, principal.Subject)
	if err != nil {
		return nil, err
	}
	return convertPreferenceReply(pref), nil
}

func (s *PushService) UpdatePreference(ctx context.Context, req *pushv1.UpdatePreferenceRequest) (*pushv1.Preference, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, pushv1.ErrorChannelNotSupported("missing authenticated user")
	}
	channels := make([]biz.PushChannelConfig, 0, len(req.GetChannels()))
	for _, ch := range req.GetChannels() {
		channels = append(channels, biz.PushChannelConfig{
			ChannelType: ch.GetChannelType(),
			Target:      ch.GetTarget(),
			Enabled:     ch.GetEnabled(),
			MinScore:    ch.GetMinScore(),
		})
	}
	updated, err := s.uc.UpdatePreference(ctx, &biz.Preference{
		UserID:     principal.Subject,
		Cities:     req.GetCities(),
		MinSalaryK: int(req.GetMinSalaryK()),
		RemoteOnly: req.GetRemoteOnly(),
		DailyLimit: int(req.GetDailyLimit()),
		QuietHours: req.GetQuietHours(),
		Channels:   channels,
	})
	if err != nil {
		return nil, err
	}
	return convertPreferenceReply(updated), nil
}

func (s *PushService) TestPushChannel(ctx context.Context, req *pushv1.TestPushChannelRequest) (*pushv1.TestPushChannelReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, pushv1.ErrorChannelNotSupported("missing authenticated user")
	}
	res, err := s.uc.TestChannel(ctx, principal.Subject, req.GetChannelType(), req.GetTarget())
	if err != nil {
		return &pushv1.TestPushChannelReply{Ok: false, Message: err.Error()}, nil
	}
	return &pushv1.TestPushChannelReply{
		Ok:            res.IsReached || res.Status == biz.DeliveryStatusPending,
		Message:       res.Status,
		ExternalMsgId: res.ExternalMsgID,
	}, nil
}

func (s *PushService) TriggerPush(ctx context.Context, req *pushv1.TriggerPushRequest) (*pushv1.TriggerPushReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, pushv1.ErrorChannelNotSupported("missing authenticated user")
	}
	notifCount, reachedCount, deliveries, err := s.uc.TriggerPush(ctx, principal.Subject, req.GetDryRun())
	if err != nil {
		return nil, err
	}
	out := make([]*pushv1.NotificationDelivery, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, convertDeliveryReply(d))
	}
	return &pushv1.TriggerPushReply{
		NotificationCount: int32(notifCount),
		ReachedCount:      int32(reachedCount),
		Deliveries:        out,
	}, nil
}

func (s *PushService) ListDeliveries(ctx context.Context, req *pushv1.ListDeliveriesRequest) (*pushv1.ListDeliveriesReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, pushv1.ErrorChannelNotSupported("missing authenticated user")
	}
	items, total, err := s.uc.ListDeliveries(ctx, principal.Subject, req.GetChannelType(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*pushv1.NotificationDelivery, 0, len(items))
	for _, d := range items {
		out = append(out, convertDeliveryReply(d))
	}
	return &pushv1.ListDeliveriesReply{Items: out, Total: int32(total)}, nil
}

func (s *PushService) AdminBatchPushJob(ctx context.Context, req *pushv1.AdminBatchPushJobRequest) (*pushv1.AdminBatchPushJobReply, error) {
	filters := make([]biz.SkillLevelFilter, 0, len(req.GetFilters()))
	for _, f := range req.GetFilters() {
		filters = append(filters, biz.SkillLevelFilter{
			Keyword: f.GetKeyword(),
			Level:   f.GetLevel(),
		})
	}
	task, err := s.uc.StartManualPushJob(ctx, req.GetJobId(), filters, req.GetUserIds(), req.GetOperatorName())
	if err != nil {
		return nil, err
	}
	return &pushv1.AdminBatchPushJobReply{
		TargetUserCount: int32(task.MatchedUsers),
		Channels:        task.Channels,
		Task:            convertAutoPushTask(task),
	}, nil
}

func convertAutoPushTask(t *biz.AutoPushTask) *pushv1.AutoPushTaskStatus {
	if t == nil {
		return &pushv1.AutoPushTaskStatus{
			HasTask: false,
			Status:  biz.AutoPushStatusIdle,
		}
	}
	out := &pushv1.AutoPushTaskStatus{
		HasTask:        true,
		TaskId:         t.TaskID,
		JobId:          t.JobID,
		JobTitle:       t.JobTitle,
		JobCompany:     t.JobCompany,
		Mode:           t.Mode,
		OperatorName:   t.OperatorName,
		Status:         t.Status,
		MinScore:       t.MinScore,
		MatchedUsers:   int32(t.MatchedUsers),
		ProcessedUsers: int32(t.ProcessedUsers),
		SuccessUsers:   int32(t.SuccessUsers),
		DeliveryCount:  int32(t.DeliveryCount),
		ReachedCount:   int32(t.ReachedCount),
		Channels:       t.Channels,
		Message:        t.Message,
		StartedAt:      timestamppb.New(t.StartedAt),
	}
	if t.FinishedAt != nil {
		out.FinishedAt = timestamppb.New(*t.FinishedAt)
	}
	return out
}

func (s *PushService) AdminStartAutoPushJob(ctx context.Context, req *pushv1.AdminStartAutoPushJobRequest) (*pushv1.AutoPushTaskStatus, error) {
	task, err := s.uc.StartAutoPushJob(ctx, req.GetJobId(), req.GetMinScore(), req.GetOperatorName())
	if err != nil {
		return nil, err
	}
	return convertAutoPushTask(task), nil
}

func (s *PushService) AdminGetAutoPushTask(_ context.Context, _ *pushv1.AdminGetAutoPushTaskRequest) (*pushv1.AutoPushTaskStatus, error) {
	return convertAutoPushTask(s.uc.GetAutoPushTask()), nil
}

func (s *PushService) AdminAckAutoPushTask(_ context.Context, req *pushv1.AdminAckAutoPushTaskRequest) (*pushv1.AutoPushTaskStatus, error) {
	task, err := s.uc.AckAutoPushTask(req.GetTaskId())
	if err != nil {
		return nil, err
	}
	return convertAutoPushTask(task), nil
}

func (s *PushService) AdminOpenJobByTicket(ctx context.Context, req *pushv1.AdminOpenJobByTicketRequest) (*pushv1.AdminOpenJobByTicketReply, error) {
	res, err := s.uc.OpenJobByTicket(ctx, req.GetTicket())
	if err != nil {
		return nil, err
	}
	if !res.Valid || res.Job == nil {
		return &pushv1.AdminOpenJobByTicketReply{
			Valid:  false,
			Reason: res.Reason,
		}, nil
	}
	out := &pushv1.AdminOpenJobByTicketReply{
		Valid:       true,
		FirstOpen:   res.FirstOpen,
		JobId:       res.Job.JobID,
		Title:       res.Job.Title,
		Company:     res.Job.Company,
		City:        res.Job.City,
		Remote:      res.Job.Remote,
		SalaryMinK:  int32(res.Job.SalaryMinK),
		SalaryMaxK:  int32(res.Job.SalaryMaxK),
		Url:         res.Job.URL,
		Description: res.Job.Description,
		Tags:        res.Job.Tags,
		Status:      res.Job.Status,
		PublishedAt: timestamppb.New(res.Job.PublishedAt),
	}
	if res.OpenedAt != nil {
		out.OpenedAt = timestamppb.New(*res.OpenedAt)
	}
	return out, nil
}

func (s *PushService) AdminGetJobPushStats(ctx context.Context, req *pushv1.AdminGetJobPushStatsRequest) (*pushv1.AdminGetJobPushStatsReply, error) {
	stats, err := s.uc.GetJobPushStats(ctx, req.GetJobIds())
	if err != nil {
		return nil, err
	}
	out := make([]*pushv1.JobPushStatItem, 0, len(stats))
	for _, st := range stats {
		out = append(out, &pushv1.JobPushStatItem{
			JobId:       st.JobID,
			PushedCount: int32(st.PushedCount),
			OpenedCount: int32(st.OpenedCount),
			OpenRate:    st.OpenRate,
		})
	}
	return &pushv1.AdminGetJobPushStatsReply{Items: out}, nil
}

func (s *PushService) AdminListJobPushBatches(ctx context.Context, req *pushv1.AdminListJobPushBatchesRequest) (*pushv1.AdminListJobPushBatchesReply, error) {
	items, total, err := s.uc.ListJobPushBatches(ctx, req.GetJobId(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*pushv1.JobPushBatchItem, 0, len(items))
	for _, b := range items {
		it := &pushv1.JobPushBatchItem{
			BatchId:       b.BatchID,
			JobId:         b.JobID,
			Mode:          b.Mode,
			OperatorName:  b.OperatorName,
			Status:        b.Status,
			TargetUsers:   int32(b.TargetUsers),
			SuccessUsers:  int32(b.SuccessUsers),
			OpenedUsers:   int32(b.OpenedUsers),
			DeliveryCount: int32(b.DeliveryCount),
			ReachedCount:  int32(b.ReachedCount),
			OpenRate:      b.OpenRate,
			Channels:      b.Channels,
			FilterSummary: b.FilterSummary,
			StartedAt:     timestamppb.New(b.StartedAt),
		}
		if b.FinishedAt != nil {
			it.FinishedAt = timestamppb.New(*b.FinishedAt)
		}
		out = append(out, it)
	}
	return &pushv1.AdminListJobPushBatchesReply{Items: out, Total: int32(total)}, nil
}
