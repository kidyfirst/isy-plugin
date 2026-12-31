package service

import (
	"context"
	"slices"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/atreus/middleware/auth"
	skillv1 "github.com/atreus-go/idl/skill/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// SkillService implements skill.v1.SkillServiceServer.
type SkillService struct {
	skillv1.UnimplementedSkillServiceServer
	uc     *biz.SkillUsecase
	authUC *biz.AuthUsecase
}

// NewSkillService creates a SkillService.
func NewSkillService(uc *biz.SkillUsecase, authUC *biz.AuthUsecase) *SkillService {
	return &SkillService{uc: uc, authUC: authUC}
}

func toBizOrigin(origin skillv1.SkillOrigin) biz.SkillOrigin {
	switch origin {
	case skillv1.SkillOrigin_SKILL_ORIGIN_USER_PROMPT:
		return biz.SkillOriginUserPrompt
	case skillv1.SkillOrigin_SKILL_ORIGIN_TOOL_ACTION:
		return biz.SkillOriginToolAction
	case skillv1.SkillOrigin_SKILL_ORIGIN_ASSISTANT_OUTPUT:
		return biz.SkillOriginAssistantOutput
	default:
		return ""
	}
}

func toProtoOrigin(origin biz.SkillOrigin) skillv1.SkillOrigin {
	switch origin {
	case biz.SkillOriginUserPrompt:
		return skillv1.SkillOrigin_SKILL_ORIGIN_USER_PROMPT
	case biz.SkillOriginToolAction:
		return skillv1.SkillOrigin_SKILL_ORIGIN_TOOL_ACTION
	case biz.SkillOriginAssistantOutput:
		return skillv1.SkillOrigin_SKILL_ORIGIN_ASSISTANT_OUTPUT
	default:
		return skillv1.SkillOrigin_SKILL_ORIGIN_UNSPECIFIED
	}
}

func convertSkillProfileReply(in biz.SkillProfile) *skillv1.SkillProfileItem {
	src := make(map[string]int32, len(in.SourceBreakdown))
	for k, v := range in.SourceBreakdown {
		src[k] = int32(v)
	}
	orig := make(map[string]int32, len(in.OriginBreakdown))
	for k, v := range in.OriginBreakdown {
		orig[k] = int32(v)
	}
	return &skillv1.SkillProfileItem{
		Keyword:         in.Keyword,
		Category:        in.Category,
		Score_7D:        in.Score7d,
		Score_30D:       in.Score30d,
		TotalHits:       int32(in.TotalHits),
		SourceBreakdown: src,
		OriginBreakdown: orig,
		Trend:           in.Trend,
		Pinned:          in.Pinned,
		Muted:           in.Muted,
		FirstSeenAt:     timestamppb.New(in.FirstSeenAt),
		LastSeenAt:      timestamppb.New(in.LastSeenAt),
	}
}

func (s *SkillService) ReportDailySkills(ctx context.Context, req *skillv1.ReportDailySkillsRequest) (*skillv1.ReportDailySkillsReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, skillv1.ErrorUnauthorizedInternal("missing authenticated user")
	}
	items := make([]biz.SkillReportItem, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, biz.SkillReportItem{
			Keyword:     it.GetKeyword(),
			Category:    it.GetCategory(),
			SourceAgent: it.GetSourceAgent(),
			Origin:      toBizOrigin(it.GetOrigin()),
			Count:       int(it.GetCount()),
			Weight:      it.GetWeight(),
		})
	}
	reportID, accepted, updatedAt, err := s.uc.ReportDailySkills(ctx, principal.Subject, req.GetDeviceId(), req.GetReportDate(), items)
	if err != nil {
		return nil, err
	}
	return &skillv1.ReportDailySkillsReply{
		ReportId:      reportID,
		AcceptedItems: int32(accepted),
		UpdatedAt:     timestamppb.New(updatedAt),
	}, nil
}

func (s *SkillService) GetSkillProfile(ctx context.Context, req *skillv1.GetSkillProfileRequest) (*skillv1.GetSkillProfileReply, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, skillv1.ErrorUnauthorizedInternal("missing authenticated user")
	}
	skills, err := s.uc.GetProfile(ctx, principal.Subject, int(req.GetWindowDays()), req.GetOriginFilter(), req.GetAgentFilter())
	if err != nil {
		return nil, err
	}
	items := make([]*skillv1.SkillProfileItem, 0, len(skills))
	for _, sp := range skills {
		items = append(items, convertSkillProfileReply(sp))
	}
	return &skillv1.GetSkillProfileReply{
		UserId:    principal.Subject,
		TopSkills: items,
		UpdatedAt: timestamppb.New(time.Now().UTC()),
	}, nil
}

func (s *SkillService) UpdateSkillItem(ctx context.Context, req *skillv1.UpdateSkillItemRequest) (*skillv1.SkillProfileItem, error) {
	principal, ok := auth.FromContext(ctx)
	if !ok || principal.Subject == "" {
		return nil, skillv1.ErrorUnauthorizedInternal("missing authenticated user")
	}
	var pinned, muted *bool
	if mask := req.GetUpdateMask(); mask != nil && len(mask.GetPaths()) > 0 {
		if slices.Contains(mask.GetPaths(), "pinned") {
			v := req.GetPinned()
			pinned = &v
		}
		if slices.Contains(mask.GetPaths(), "muted") {
			v := req.GetMuted()
			muted = &v
		}
	} else {
		p, m := req.GetPinned(), req.GetMuted()
		pinned, muted = &p, &m
	}
	updated, err := s.uc.UpdateSkillItem(ctx, principal.Subject, req.GetKeyword(), pinned, muted)
	if err != nil {
		return nil, err
	}
	return convertSkillProfileReply(*updated), nil
}

func (s *SkillService) AdminListUsers(ctx context.Context, req *skillv1.AdminListUsersRequest) (*skillv1.AdminListUsersReply, error) {
	users, total, err := s.authUC.ListUsers(ctx, req.GetQuery(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	items := make([]*skillv1.AdminUserSummary, 0, len(users))
	for _, u := range users {
		items = append(items, &skillv1.AdminUserSummary{
			UserId:       u.UserID,
			Email:        u.Email,
			IsGuest:      u.IsGuest,
			SkillCount:   int32(u.SkillCount),
			ActiveAgents: u.ActiveAgents,
			LastActiveAt: timestamppb.New(u.LastActiveAt),
			CreatedAt:    timestamppb.New(u.CreatedAt),
		})
	}
	return &skillv1.AdminListUsersReply{Items: items, Total: int32(total)}, nil
}

func (s *SkillService) AdminGetUserSkillProfile(ctx context.Context, req *skillv1.AdminGetUserSkillProfileRequest) (*skillv1.GetSkillProfileReply, error) {
	skills, err := s.uc.GetProfile(ctx, req.GetUserId(), int(req.GetWindowDays()), req.GetOriginFilter(), "")
	if err != nil {
		return nil, err
	}
	items := make([]*skillv1.SkillProfileItem, 0, len(skills))
	for _, sp := range skills {
		items = append(items, convertSkillProfileReply(sp))
	}
	return &skillv1.GetSkillProfileReply{
		UserId:    req.GetUserId(),
		TopSkills: items,
		UpdatedAt: timestamppb.New(time.Now().UTC()),
	}, nil
}

func (s *SkillService) AdminListUserSkillReports(ctx context.Context, req *skillv1.AdminListUserSkillReportsRequest) (*skillv1.AdminListUserSkillReportsReply, error) {
	reports, total, err := s.uc.ListUserReports(ctx, req.GetUserId(), int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*skillv1.SkillReportSnapshot, 0, len(reports))
	for _, rep := range reports {
		items := make([]*skillv1.SkillReportItemInput, 0, len(rep.Items))
		for _, it := range rep.Items {
			items = append(items, &skillv1.SkillReportItemInput{
				Keyword:     it.Keyword,
				Category:    it.Category,
				SourceAgent: it.SourceAgent,
				Origin:      toProtoOrigin(it.Origin),
				Count:       int32(it.Count),
				Weight:      it.Weight,
			})
		}
		out = append(out, &skillv1.SkillReportSnapshot{
			ReportId:     rep.ReportID,
			UserId:       rep.UserID,
			DeviceId:     rep.DeviceID,
			ReportDate:   rep.ReportDate,
			SourceAgents: rep.SourceAgents,
			TotalHits:    int32(rep.TotalHits),
			Items:        items,
			UpdatedAt:    timestamppb.New(rep.UpdatedAt),
		})
	}
	return &skillv1.AdminListUserSkillReportsReply{Items: out, Total: int32(total)}, nil
}

func (s *SkillService) AdminListAgents(ctx context.Context, req *skillv1.AdminListAgentsRequest) (*skillv1.AdminListAgentsReply, error) {
	agents, err := s.uc.ListAgents(ctx, req.GetIncludeDisabled())
	if err != nil {
		return nil, err
	}
	out := make([]*skillv1.AgentInfo, 0, len(agents))
	for _, a := range agents {
		out = append(out, &skillv1.AgentInfo{
			AgentId:     a.AgentID,
			DisplayName: a.DisplayName,
			Icon:        a.Icon,
			Enabled:     a.Enabled,
			SortOrder:   int32(a.SortOrder),
			ActiveUsers: int32(a.ActiveUsers),
			UpdatedAt:   timestamppb.New(a.UpdatedAt),
		})
	}
	return &skillv1.AdminListAgentsReply{Items: out, Total: int32(len(out))}, nil
}

func (s *SkillService) AdminUpsertAgent(ctx context.Context, req *skillv1.AdminUpsertAgentRequest) (*skillv1.AgentInfo, error) {
	agent, err := s.uc.UpsertAgent(ctx, &biz.AgentInfo{
		AgentID:     req.GetAgentId(),
		DisplayName: req.GetDisplayName(),
		Icon:        req.GetIcon(),
		Enabled:     req.GetEnabled(),
		SortOrder:   int(req.GetSortOrder()),
	})
	if err != nil {
		return nil, err
	}
	return &skillv1.AgentInfo{
		AgentId:     agent.AgentID,
		DisplayName: agent.DisplayName,
		Icon:        agent.Icon,
		Enabled:     agent.Enabled,
		SortOrder:   int32(agent.SortOrder),
		ActiveUsers: int32(agent.ActiveUsers),
		UpdatedAt:   timestamppb.New(agent.UpdatedAt),
	}, nil
}

func (s *SkillService) AdminListExistingSkills(ctx context.Context, req *skillv1.AdminListExistingSkillsRequest) (*skillv1.AdminListExistingSkillsReply, error) {
	items, err := s.uc.ListExistingSkills(ctx, req.GetQuery())
	if err != nil {
		return nil, err
	}
	out := make([]*skillv1.ExistingSkillOption, 0, len(items))
	for _, it := range items {
		out = append(out, &skillv1.ExistingSkillOption{
			Keyword:   it.Keyword,
			Category:  it.Category,
			UserCount: int32(it.UserCount),
			TotalHits: int32(it.TotalHits),
		})
	}
	return &skillv1.AdminListExistingSkillsReply{Items: out, Total: int32(len(out))}, nil
}

func (s *SkillService) AdminFilterUsersBySkills(ctx context.Context, req *skillv1.AdminFilterUsersBySkillsRequest) (*skillv1.AdminFilterUsersBySkillsReply, error) {
	filters := make([]biz.SkillLevelFilter, 0, len(req.GetFilters()))
	for _, f := range req.GetFilters() {
		filters = append(filters, biz.SkillLevelFilter{
			Keyword: f.GetKeyword(),
			Level:   f.GetLevel(),
		})
	}
	users, total, err := s.uc.FilterUsersBySkills(ctx, filters, int(req.GetPageOffset()), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := make([]*skillv1.FilteredUserItem, 0, len(users))
	for _, u := range users {
		hits := make([]*skillv1.MatchedSkillHit, 0, len(u.MatchedSkills))
		for _, h := range u.MatchedSkills {
			hits = append(hits, &skillv1.MatchedSkillHit{
				Keyword:    h.Keyword,
				TotalHits:  int32(h.TotalHits),
				Level:      h.Level,
				Rank:       int32(h.Rank),
				TotalUsers: int32(h.TotalUsers),
			})
		}
		out = append(out, &skillv1.FilteredUserItem{
			UserId:        u.UserID,
			Email:         u.Email,
			IsGuest:       u.IsGuest,
			SkillCount:    int32(u.SkillCount),
			ActiveAgents:  u.ActiveAgents,
			MatchedSkills: hits,
			LastActiveAt:  timestamppb.New(u.LastActiveAt),
		})
	}
	return &skillv1.AdminFilterUsersBySkillsReply{Items: out, Total: int32(total)}, nil
}
