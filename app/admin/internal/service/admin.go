// Package service implements admin.v1.AdminServiceServer over HTTP POST binary Protobuf.
package service

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/atreus-go/app/admin/internal/biz"
	"github.com/atreus-go/atreus/middleware/auth"
	adminv1 "github.com/atreus-go/idl/admin/v1"
	jobv1 "github.com/atreus-go/idl/job/v1"
	pushv1 "github.com/atreus-go/idl/push/v1"
	skillv1 "github.com/atreus-go/idl/skill/v1"
	"github.com/google/wire"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ProviderSet is the Wire provider set for the admin service layer.
var ProviderSet = wire.NewSet(NewIsyClients, NewAdminService)

// IsyClients wraps gRPC clients pointing at app/isy.
type IsyClients struct {
	Skill skillv1.SkillServiceClient
	Job   jobv1.JobServiceClient
	Push  pushv1.PushServiceClient
}

// NewIsyClients dials app/isy using ATREUS_ISY_GRPC_ADDR and injects the internal service token.
func NewIsyClients() (*IsyClients, func(), error) {
	endpoint := os.Getenv("ATREUS_ISY_GRPC_ADDR")
	if endpoint == "" {
		endpoint = "127.0.0.1:9000"
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = conn.Close() }
	return &IsyClients{
		Skill: skillv1.NewSkillServiceClient(conn),
		Job:   jobv1.NewJobServiceClient(conn),
		Push:  pushv1.NewPushServiceClient(conn),
	}, cleanup, nil
}

// AdminService implements admin.v1.AdminServiceServer.
type AdminService struct {
	adminv1.UnimplementedAdminServiceServer
	uc  *biz.AdminUsecase
	isy *IsyClients
}

// NewAdminService creates an AdminService.
func NewAdminService(uc *biz.AdminUsecase, isy *IsyClients) *AdminService {
	return &AdminService{uc: uc, isy: isy}
}

func withInternalAuth(ctx context.Context) context.Context {
	token := os.Getenv("ATREUS_INTERNAL_SERVICE_TOKEN")
	if token == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
}

func (s *AdminService) requirePermission(ctx context.Context, perm string) (*biz.AdminAccount, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, adminv1.ErrorInvalidCredentials("missing admin session")
	}
	permsRaw := principal.Claims["permissions"]
	var perms []string
	if permsRaw != "" {
		perms = strings.Split(permsRaw, ",")
	}
	if !biz.HasPermission(perms, perm) {
		return nil, adminv1.ErrorForbidden("missing permission: %s", perm)
	}
	return &biz.AdminAccount{
		AdminID:     principal.Subject,
		Username:    principal.Claims["username"],
		Role:        principal.Claims["role"],
		Permissions: perms,
	}, nil
}

func toProtoAdmin(acc *biz.AdminAccount) *adminv1.AdminAccount {
	return &adminv1.AdminAccount{
		AdminId:     acc.AdminID,
		Username:    acc.Username,
		DisplayName: acc.DisplayName,
		Role:        acc.Role,
		Permissions: acc.Permissions,
		Enabled:     acc.Enabled,
		CreatedAt:   timestamppb.New(acc.CreatedAt),
		UpdatedAt:   timestamppb.New(acc.UpdatedAt),
	}
}

func (s *AdminService) AdminLogin(ctx context.Context, req *adminv1.AdminLoginRequest) (*adminv1.AdminLoginReply, error) {
	acc, token, exp, err := s.uc.Login(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, adminv1.ErrorInvalidCredentials("invalid username or password")
	}
	return &adminv1.AdminLoginReply{
		AccessToken: token,
		ExpiresAt:   timestamppb.New(exp),
		Account:     toProtoAdmin(acc),
	}, nil
}

func (s *AdminService) GetAdminMe(ctx context.Context, _ *adminv1.GetAdminMeRequest) (*adminv1.AdminAccount, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, adminv1.ErrorInvalidCredentials("missing admin session")
	}
	acc, err := s.uc.GetAccount(ctx, principal.Subject)
	if err != nil {
		return nil, adminv1.ErrorAdminNotFound("%v", err)
	}
	return toProtoAdmin(acc), nil
}

func (s *AdminService) ListJobs(ctx context.Context, req *jobv1.AdminListJobsRequest) (*jobv1.AdminListJobsReply, error) {
	if _, err := s.requirePermission(ctx, "job:read"); err != nil {
		return nil, err
	}
	return s.isy.Job.AdminListJobs(withInternalAuth(ctx), req)
}

func (s *AdminService) CreateJob(ctx context.Context, req *jobv1.AdminCreateJobRequest) (*jobv1.JobItem, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	created, err := s.isy.Job.AdminCreateJob(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.create", created.GetJobId(), created.GetCompany()+":"+created.GetTitle())
	return created, nil
}

func (s *AdminService) UpdateJob(ctx context.Context, req *jobv1.AdminUpdateJobRequest) (*jobv1.JobItem, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	updated, err := s.isy.Job.AdminUpdateJob(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.update", updated.GetJobId(), updated.GetStatus())
	return updated, nil
}

func (s *AdminService) DeleteJob(ctx context.Context, req *jobv1.AdminDeleteJobRequest) (*adminv1.DeleteReply, error) {
	actor, err := s.requirePermission(ctx, "job:delete")
	if err != nil {
		return nil, err
	}
	if _, err := s.isy.Job.AdminDeleteJob(withInternalAuth(ctx), req); err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.delete", req.GetJobId(), "deleted")
	return &adminv1.DeleteReply{Deleted: true}, nil
}

func (s *AdminService) BatchImportJobs(ctx context.Context, req *jobv1.AdminBatchImportJobsRequest) (*jobv1.AdminBatchImportJobsReply, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	reply, err := s.isy.Job.AdminBatchImportJobs(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.batch_import", "", "imported")
	return reply, nil
}

func (s *AdminService) ListUsers(ctx context.Context, req *skillv1.AdminListUsersRequest) (*skillv1.AdminListUsersReply, error) {
	if _, err := s.requirePermission(ctx, "user:read"); err != nil {
		return nil, err
	}
	return s.isy.Skill.AdminListUsers(withInternalAuth(ctx), req)
}

func (s *AdminService) GetUserSkillProfile(ctx context.Context, req *skillv1.AdminGetUserSkillProfileRequest) (*skillv1.GetSkillProfileReply, error) {
	actor, err := s.requirePermission(ctx, "profile:read")
	if err != nil {
		return nil, err
	}
	reply, err := s.isy.Skill.AdminGetUserSkillProfile(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "user.profile.read", req.GetUserId(), "viewed skill profile")
	return reply, nil
}

func (s *AdminService) ListUserSkillReports(ctx context.Context, req *skillv1.AdminListUserSkillReportsRequest) (*skillv1.AdminListUserSkillReportsReply, error) {
	actor, err := s.requirePermission(ctx, "profile:read")
	if err != nil {
		return nil, err
	}
	reply, err := s.isy.Skill.AdminListUserSkillReports(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "user.reports.read", req.GetUserId(), "viewed skill reports")
	return reply, nil
}

func (s *AdminService) ListUserJobMatches(ctx context.Context, req *jobv1.AdminListUserJobMatchesRequest) (*jobv1.ListMatchedJobsReply, error) {
	if _, err := s.requirePermission(ctx, "profile:read"); err != nil {
		return nil, err
	}
	return s.isy.Job.AdminListUserJobMatches(withInternalAuth(ctx), req)
}

func (s *AdminService) ListAgents(ctx context.Context, req *skillv1.AdminListAgentsRequest) (*skillv1.AdminListAgentsReply, error) {
	if _, err := s.requirePermission(ctx, "agent:read"); err != nil {
		return nil, err
	}
	return s.isy.Skill.AdminListAgents(withInternalAuth(ctx), req)
}

func (s *AdminService) UpsertAgent(ctx context.Context, req *skillv1.AdminUpsertAgentRequest) (*skillv1.AgentInfo, error) {
	actor, err := s.requirePermission(ctx, "agent:write")
	if err != nil {
		return nil, err
	}
	agent, err := s.isy.Skill.AdminUpsertAgent(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "agent.upsert", agent.GetAgentId(), agent.GetDisplayName())
	return agent, nil
}

func (s *AdminService) ListAdminAccounts(ctx context.Context, req *adminv1.ListAdminAccountsRequest) (*adminv1.ListAdminAccountsReply, error) {
	if _, err := s.requirePermission(ctx, "rbac:manage"); err != nil {
		return nil, err
	}
	items, total, err := s.uc.ListAccounts(ctx, int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*adminv1.AdminAccount, 0, len(items))
	for i := range items {
		out = append(out, toProtoAdmin(&items[i]))
	}
	return &adminv1.ListAdminAccountsReply{Items: out, Total: int32(total)}, nil
}

func (s *AdminService) UpsertAdminAccount(ctx context.Context, req *adminv1.UpsertAdminAccountRequest) (*adminv1.AdminAccount, error) {
	actor, err := s.requirePermission(ctx, "rbac:manage")
	if err != nil {
		return nil, err
	}
	saved, err := s.uc.UpsertAccount(ctx, actor, &biz.AdminAccount{
		Username:    req.GetUsername(),
		DisplayName: req.GetDisplayName(),
		Role:        req.GetRole(),
		Enabled:     req.GetEnabled(),
	}, req.GetPassword())
	if err != nil {
		return nil, err
	}
	return toProtoAdmin(saved), nil
}

func (s *AdminService) ListAuditLogs(ctx context.Context, req *adminv1.ListAuditLogsRequest) (*adminv1.ListAuditLogsReply, error) {
	if _, err := s.requirePermission(ctx, "audit:read"); err != nil {
		return nil, err
	}
	items, total, err := s.uc.ListAuditLogs(ctx, req.GetAction(), req.GetAdminId(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*adminv1.AuditLogItem, 0, len(items))
	for _, it := range items {
		out = append(out, &adminv1.AuditLogItem{
			Id:        it.ID,
			AdminId:   it.AdminID,
			Username:  it.Username,
			Action:    it.Action,
			TargetId:  it.TargetID,
			Summary:   it.Summary,
			Ip:        it.IP,
			CreatedAt: timestamppb.New(it.CreatedAt),
		})
	}
	return &adminv1.ListAuditLogsReply{Items: out, Total: int32(total)}, nil
}

func (s *AdminService) ListExistingSkills(ctx context.Context, req *skillv1.AdminListExistingSkillsRequest) (*skillv1.AdminListExistingSkillsReply, error) {
	if _, err := s.requirePermission(ctx, "job:write"); err != nil {
		return nil, err
	}
	return s.isy.Skill.AdminListExistingSkills(withInternalAuth(ctx), req)
}

func (s *AdminService) FilterUsersBySkills(ctx context.Context, req *skillv1.AdminFilterUsersBySkillsRequest) (*skillv1.AdminFilterUsersBySkillsReply, error) {
	if _, err := s.requirePermission(ctx, "job:write"); err != nil {
		return nil, err
	}
	return s.isy.Skill.AdminFilterUsersBySkills(withInternalAuth(ctx), req)
}

func actorLabel(actor *biz.AdminAccount) string {
	if actor == nil {
		return "管理员"
	}
	if actor.DisplayName != "" {
		return actor.DisplayName
	}
	if actor.Username != "" {
		return actor.Username
	}
	return "管理员"
}

func (s *AdminService) BatchPushJob(ctx context.Context, req *pushv1.AdminBatchPushJobRequest) (*pushv1.AdminBatchPushJobReply, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	req.OperatorName = actorLabel(actor)
	reply, err := s.isy.Push.AdminBatchPushJob(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	taskID := ""
	if reply.GetTask() != nil {
		taskID = reply.GetTask().GetTaskId()
	}
	summary := fmt.Sprintf("mode=manual task=%s channels=%s", taskID, strings.Join(reply.GetChannels(), ","))
	s.uc.RecordAudit(ctx, actor, "job.batch_push", req.GetJobId(), summary)
	return reply, nil
}

func (s *AdminService) StartAutoPushJob(ctx context.Context, req *pushv1.AdminStartAutoPushJobRequest) (*pushv1.AutoPushTaskStatus, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	req.OperatorName = actorLabel(actor)
	reply, err := s.isy.Push.AdminStartAutoPushJob(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.auto_push.start", req.GetJobId(), fmt.Sprintf("mode=auto task=%s min_score=%.0f", reply.GetTaskId(), reply.GetMinScore()))
	return reply, nil
}

func (s *AdminService) GetAutoPushTask(ctx context.Context, req *pushv1.AdminGetAutoPushTaskRequest) (*pushv1.AutoPushTaskStatus, error) {
	if _, err := s.requirePermission(ctx, "job:read"); err != nil {
		return nil, err
	}
	return s.isy.Push.AdminGetAutoPushTask(withInternalAuth(ctx), req)
}

func (s *AdminService) AckAutoPushTask(ctx context.Context, req *pushv1.AdminAckAutoPushTaskRequest) (*pushv1.AutoPushTaskStatus, error) {
	actor, err := s.requirePermission(ctx, "job:write")
	if err != nil {
		return nil, err
	}
	reply, err := s.isy.Push.AdminAckAutoPushTask(withInternalAuth(ctx), req)
	if err != nil {
		return nil, err
	}
	s.uc.RecordAudit(ctx, actor, "job.auto_push.ack", req.GetTaskId(), "acknowledged")
	return reply, nil
}

// OpenJobByTicket is a public ticket-gated RPC (no admin JWT required).
// Open-rate tracking is strictly validated against (ticket, user_id, job_id) in app/isy.
func (s *AdminService) OpenJobByTicket(ctx context.Context, req *pushv1.AdminOpenJobByTicketRequest) (*pushv1.AdminOpenJobByTicketReply, error) {
	return s.isy.Push.AdminOpenJobByTicket(withInternalAuth(ctx), req)
}

func (s *AdminService) GetJobPushStats(ctx context.Context, req *pushv1.AdminGetJobPushStatsRequest) (*pushv1.AdminGetJobPushStatsReply, error) {
	if _, err := s.requirePermission(ctx, "job:read"); err != nil {
		return nil, err
	}
	return s.isy.Push.AdminGetJobPushStats(withInternalAuth(ctx), req)
}

func (s *AdminService) ListJobPushBatches(ctx context.Context, req *pushv1.AdminListJobPushBatchesRequest) (*pushv1.AdminListJobPushBatchesReply, error) {
	if _, err := s.requirePermission(ctx, "job:read"); err != nil {
		return nil, err
	}
	return s.isy.Push.AdminListJobPushBatches(withInternalAuth(ctx), req)
}
