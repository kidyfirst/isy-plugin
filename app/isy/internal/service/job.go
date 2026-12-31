package service

import (
	"context"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/atreus/middleware/auth"
	jobv1 "github.com/atreus-go/idl/job/v1"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// JobService implements job.v1.JobServiceServer.
type JobService struct {
	jobv1.UnimplementedJobServiceServer
	uc     *biz.JobUsecase
	pushUC *biz.PushUsecase
}

// NewJobService creates a JobService.
func NewJobService(uc *biz.JobUsecase, pushUC *biz.PushUsecase) *JobService {
	return &JobService{uc: uc, pushUC: pushUC}
}

func convertJobReply(in *biz.Job) *jobv1.JobItem {
	return &jobv1.JobItem{
		JobId:       in.JobID,
		Source:      in.Source,
		ExternalId:  in.ExternalID,
		Title:       in.Title,
		Company:     in.Company,
		City:        in.City,
		Remote:      in.Remote,
		SalaryMinK:  int32(in.SalaryMinK),
		SalaryMaxK:  int32(in.SalaryMaxK),
		Url:         in.URL,
		Description: in.Description,
		Tags:        in.Tags,
		Status:      in.Status,
		PublishedAt: timestamppb.New(in.PublishedAt),
		CreatedAt:   timestamppb.New(in.CreatedAt),
		UpdatedAt:   timestamppb.New(in.UpdatedAt),
	}
}

func convertMatchReply(in biz.JobMatch) *jobv1.MatchedJobItem {
	return &jobv1.MatchedJobItem{
		Job:             convertJobReply(in.Job),
		Score:           in.Score,
		MatchedKeywords: in.MatchedKeywords,
		MissingKeywords: in.MissingKeywords,
		FeedbackAction:  in.FeedbackAction,
		MatchedAt:       timestamppb.New(in.MatchedAt),
	}
}

func (s *JobService) ListMatchedJobs(ctx context.Context, req *jobv1.ListMatchedJobsRequest) (*jobv1.ListMatchedJobsReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, jobv1.ErrorJobNotFound("missing authenticated user")
	}
	matches, total, err := s.uc.ListMatchedJobs(ctx, principal.Subject, req.GetCity(), req.GetRemoteOnly(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*jobv1.MatchedJobItem, 0, len(matches))
	for _, m := range matches {
		out = append(out, convertMatchReply(m))
	}
	return &jobv1.ListMatchedJobsReply{Items: out, Total: int32(total)}, nil
}

func (s *JobService) GetDailyDigest(ctx context.Context, req *jobv1.GetDailyDigestRequest) (*jobv1.GetDailyDigestReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, jobv1.ErrorJobNotFound("missing authenticated user")
	}
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 3
	}

	// Only return unreached in_app pushed notifications so each push is shown ONCE.
	unreached, err := s.pushUC.ListUnreachedInAppNotifications(ctx, principal.Subject, limit)
	if err != nil {
		return nil, err
	}

	out := make([]*jobv1.MatchedJobItem, 0, len(unreached))
	for _, n := range unreached {
		job, err := s.uc.GetJob(ctx, n.JobID)
		if err != nil || job == nil {
			continue
		}
		detailURL := job.URL
		if n.Ticket != "" {
			detailURL = biz.BuildJobDetailURL(n.Ticket)
		}
		out = append(out, &jobv1.MatchedJobItem{
			Job:        convertJobReply(job),
			Score:      n.Score,
			MatchedAt:  timestamppb.New(n.CreatedAt),
			DetailUrl:  detailURL,
			OpenTicket: n.Ticket,
		})
	}

	reached := 0
	if req.GetAck() && len(unreached) > 0 {
		reached, _ = s.pushUC.AckInApp(ctx, principal.Subject)
	}
	return &jobv1.GetDailyDigestReply{
		Summary:     "it's you~ (isy) latest job matches",
		Jobs:        out,
		UnreadCount: int32(reached),
	}, nil
}

func (s *JobService) GetJob(ctx context.Context, req *jobv1.GetJobRequest) (*jobv1.JobItem, error) {
	job, err := s.uc.GetJob(ctx, req.GetJobId())
	if err != nil {
		return nil, jobv1.ErrorJobNotFound("%v", err)
	}
	return convertJobReply(job), nil
}

func (s *JobService) SubmitJobFeedback(ctx context.Context, req *jobv1.SubmitJobFeedbackRequest) (*emptypb.Empty, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, jobv1.ErrorJobNotFound("missing authenticated user")
	}
	if err := s.uc.SubmitFeedback(ctx, principal.Subject, req.GetJobId(), req.GetAction(), req.GetReason()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *JobService) AdminCreateJob(ctx context.Context, req *jobv1.AdminCreateJobRequest) (*jobv1.JobItem, error) {
	created, err := s.uc.CreateJob(ctx, &biz.Job{
		Source:      req.GetSource(),
		ExternalID:  req.GetExternalId(),
		Title:       req.GetTitle(),
		Company:     req.GetCompany(),
		City:        req.GetCity(),
		Remote:      req.GetRemote(),
		SalaryMinK:  int(req.GetSalaryMinK()),
		SalaryMaxK:  int(req.GetSalaryMaxK()),
		URL:         req.GetUrl(),
		Description: req.GetDescription(),
		Tags:        req.GetTags(),
		Status:      req.GetStatus(),
	})
	if err != nil {
		return nil, err
	}
	return convertJobReply(created), nil
}

func (s *JobService) AdminUpdateJob(ctx context.Context, req *jobv1.AdminUpdateJobRequest) (*jobv1.JobItem, error) {
	current, err := s.uc.GetJob(ctx, req.GetJobId())
	if err != nil {
		return nil, jobv1.ErrorJobNotFound("%v", err)
	}
	if req.GetTitle() != "" {
		current.Title = req.GetTitle()
	}
	if req.GetCompany() != "" {
		current.Company = req.GetCompany()
	}
	if req.GetCity() != "" {
		current.City = req.GetCity()
	}
	current.Remote = req.GetRemote()
	if req.GetSalaryMinK() > 0 {
		current.SalaryMinK = int(req.GetSalaryMinK())
	}
	if req.GetSalaryMaxK() > 0 {
		current.SalaryMaxK = int(req.GetSalaryMaxK())
	}
	if req.GetUrl() != "" {
		current.URL = req.GetUrl()
	}
	if req.GetDescription() != "" {
		current.Description = req.GetDescription()
	}
	if len(req.GetTags()) > 0 {
		current.Tags = req.GetTags()
	}
	if req.GetStatus() != "" {
		current.Status = req.GetStatus()
	}
	updated, err := s.uc.UpdateJob(ctx, current)
	if err != nil {
		return nil, err
	}
	return convertJobReply(updated), nil
}

func (s *JobService) AdminDeleteJob(ctx context.Context, req *jobv1.AdminDeleteJobRequest) (*emptypb.Empty, error) {
	if err := s.uc.DeleteJob(ctx, req.GetJobId()); err != nil {
		return nil, jobv1.ErrorJobNotFound("%v", err)
	}
	return &emptypb.Empty{}, nil
}

func (s *JobService) AdminBatchImportJobs(ctx context.Context, req *jobv1.AdminBatchImportJobsRequest) (*jobv1.AdminBatchImportJobsReply, error) {
	jobs := make([]*biz.Job, 0, len(req.GetJobs()))
	for _, j := range req.GetJobs() {
		jobs = append(jobs, &biz.Job{
			Source:      j.GetSource(),
			ExternalID:  j.GetExternalId(),
			Title:       j.GetTitle(),
			Company:     j.GetCompany(),
			City:        j.GetCity(),
			Remote:      j.GetRemote(),
			SalaryMinK:  int(j.GetSalaryMinK()),
			SalaryMaxK:  int(j.GetSalaryMaxK()),
			URL:         j.GetUrl(),
			Description: j.GetDescription(),
			Tags:        j.GetTags(),
			Status:      j.GetStatus(),
		})
	}
	imported, skipped, err := s.uc.BatchImportJobs(ctx, jobs)
	if err != nil {
		return nil, err
	}
	return &jobv1.AdminBatchImportJobsReply{
		ImportedCount: int32(imported),
		SkippedCount:  int32(skipped),
	}, nil
}

func (s *JobService) AdminListJobs(ctx context.Context, req *jobv1.AdminListJobsRequest) (*jobv1.AdminListJobsReply, error) {
	jobs, total, err := s.uc.ListJobs(ctx, req.GetQuery(), req.GetStatus(), req.GetSource(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*jobv1.JobItem, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, convertJobReply(j))
	}
	return &jobv1.AdminListJobsReply{Items: out, Total: int32(total)}, nil
}

func (s *JobService) AdminListUserJobMatches(ctx context.Context, req *jobv1.AdminListUserJobMatchesRequest) (*jobv1.ListMatchedJobsReply, error) {
	matches, total, err := s.uc.ListMatchedJobs(ctx, req.GetUserId(), "", false, int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*jobv1.MatchedJobItem, 0, len(matches))
	for _, m := range matches {
		out = append(out, convertMatchReply(m))
	}
	return &jobv1.ListMatchedJobsReply{Items: out, Total: int32(total)}, nil
}
