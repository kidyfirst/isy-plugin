package biz

import (
	"context"
	"strings"
	"time"

	"github.com/atreus-go/atreus/log"
)

// SkillReportSnapshot stores a single idempotent daily upload batch.
type SkillReportSnapshot struct {
	ReportID     int64
	UserID       string
	DeviceID     string
	ReportDate   string
	SourceAgents []string
	TotalHits    int
	Items        []SkillReportItem
	UpdatedAt    time.Time
}

// SkillRepo persists skill reports, aggregated profiles, and the open agent registry.
type SkillRepo interface {
	UpsertDailyReport(ctx context.Context, userID, deviceID, reportDate string, items []SkillReportItem) (int64, int, time.Time, error)
	ListProfile(ctx context.Context, userID string, windowDays int, originFilter, agentFilter string) ([]SkillProfile, error)
	UpdateSkillFlags(ctx context.Context, userID, keyword string, pinned, muted *bool) (*SkillProfile, error)
	ListUserReports(ctx context.Context, userID string, opt ListOption) ([]SkillReportSnapshot, int, error)
	ListAgents(ctx context.Context, includeDisabled bool) ([]AgentInfo, error)
	UpsertAgent(ctx context.Context, agent *AgentInfo) (*AgentInfo, error)
	ListExistingSkills(ctx context.Context, query string) ([]ExistingSkillOption, error)
	FilterUsersBySkills(ctx context.Context, filters []SkillLevelFilter, opt ListOption) ([]FilteredUserItem, int, error)
}

// SkillUsecase orchestrates skill ingestion, profile queries, and agent registry management.
type SkillUsecase struct {
	repo SkillRepo
	log  *log.Helper
}

// NewSkillUsecase creates a SkillUsecase.
func NewSkillUsecase(repo SkillRepo, logger log.Logger) *SkillUsecase {
	return &SkillUsecase{
		repo: repo,
		log:  log.NewHelper(logger),
	}
}

// ReportDailySkills validates open agent IDs and persists an idempotent daily batch.
func (uc *SkillUsecase) ReportDailySkills(ctx context.Context, userID, deviceID, reportDate string, items []SkillReportItem) (int64, int, time.Time, error) {
	normalized := make([]SkillReportItem, 0, len(items))
	for _, item := range items {
		if err := ValidateAgentID(item.SourceAgent); err != nil {
			return 0, 0, time.Time{}, err
		}
		item.Keyword = strings.ToLower(strings.TrimSpace(item.Keyword))
		item.Category = strings.ToLower(strings.TrimSpace(item.Category))
		if item.Weight <= 0 {
			item.Weight = 1.0
		}
		normalized = append(normalized, item)
	}
	reportID, accepted, updatedAt, err := uc.repo.UpsertDailyReport(ctx, userID, deviceID, reportDate, normalized)
	if err != nil {
		return 0, 0, time.Time{}, err
	}
	uc.log.WithContext(ctx).Infow("msg", "daily skills reported", "user_id", userID, "report_date", reportDate, "items", accepted)
	return reportID, accepted, updatedAt, nil
}

// GetProfile retrieves a user's aggregated skill profile.
func (uc *SkillUsecase) GetProfile(ctx context.Context, userID string, windowDays int, originFilter, agentFilter string) ([]SkillProfile, error) {
	if windowDays == 0 {
		windowDays = 30
	}
	return uc.repo.ListProfile(ctx, userID, windowDays, originFilter, agentFilter)
}

// UpdateSkillItem updates pinned/muted flags on one capability keyword.
func (uc *SkillUsecase) UpdateSkillItem(ctx context.Context, userID, keyword string, pinned, muted *bool) (*SkillProfile, error) {
	return uc.repo.UpdateSkillFlags(ctx, userID, strings.ToLower(strings.TrimSpace(keyword)), pinned, muted)
}

// ListUserReports returns historical daily snapshots for admin inspection.
func (uc *SkillUsecase) ListUserReports(ctx context.Context, userID string, offset, limit int) ([]SkillReportSnapshot, int, error) {
	return uc.repo.ListUserReports(ctx, userID, ResolveListOption(offset, limit))
}

// ListAgents returns registered agent adapters.
func (uc *SkillUsecase) ListAgents(ctx context.Context, includeDisabled bool) ([]AgentInfo, error) {
	return uc.repo.ListAgents(ctx, includeDisabled)
}

// UpsertAgent creates or updates an entry in agent_registry.
func (uc *SkillUsecase) UpsertAgent(ctx context.Context, agent *AgentInfo) (*AgentInfo, error) {
	if err := ValidateAgentID(agent.AgentID); err != nil {
		return nil, err
	}
	return uc.repo.UpsertAgent(ctx, agent)
}

// ListExistingSkills returns distinct skill keywords present across user profiles.
func (uc *SkillUsecase) ListExistingSkills(ctx context.Context, query string) ([]ExistingSkillOption, error) {
	return uc.repo.ListExistingSkills(ctx, strings.ToLower(strings.TrimSpace(query)))
}

// FilterUsersBySkills filters users matching all provided skill-tier rules (AND semantics).
func (uc *SkillUsecase) FilterUsersBySkills(ctx context.Context, filters []SkillLevelFilter, offset, limit int) ([]FilteredUserItem, int, error) {
	normalized := make([]SkillLevelFilter, 0, len(filters))
	for _, f := range filters {
		kw := strings.ToLower(strings.TrimSpace(f.Keyword))
		lvl := strings.ToLower(strings.TrimSpace(f.Level))
		if kw == "" {
			continue
		}
		if lvl != SkillTierTop10 && lvl != SkillTierTop50 && lvl != SkillTierLow {
			continue
		}
		normalized = append(normalized, SkillLevelFilter{Keyword: kw, Level: lvl})
	}
	return uc.repo.FilterUsersBySkills(ctx, normalized, ResolveListOption(offset, limit))
}
