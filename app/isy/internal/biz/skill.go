package biz

import (
	"errors"
	"math"
	"regexp"
	"time"
)

// SkillOrigin identifies how a skill keyword was observed.
type SkillOrigin string

const (
	SkillOriginUserPrompt      SkillOrigin = "user_prompt"
	SkillOriginToolAction      SkillOrigin = "tool_action"
	SkillOriginAssistantOutput SkillOrigin = "assistant_output"
)

// Skill tier levels ranked by total_hits across all users holding a skill.
const (
	SkillTierTop10 = "top10"
	SkillTierTop50 = "top50"
	SkillTierLow   = "low"
)

// ExistingSkillOption summarizes a skill keyword that exists in user profiles.
type ExistingSkillOption struct {
	Keyword   string
	Category  string
	UserCount int
	TotalHits int
}

// SkillLevelFilter filters users by a skill keyword and its rank tier.
type SkillLevelFilter struct {
	Keyword string
	Level   string
}

// MatchedSkillHit describes a user's rank and hit count for a filtered skill.
type MatchedSkillHit struct {
	Keyword    string
	TotalHits  int
	Level      string
	Rank       int
	TotalUsers int
}

// FilteredUserItem represents a user matching skill-tier filter rules.
type FilteredUserItem struct {
	UserID        string
	Email         string
	IsGuest       bool
	SkillCount    int
	ActiveAgents  []string
	MatchedSkills []MatchedSkillHit
	LastActiveAt  time.Time
}

// ClassifySkillTier classifies a 1-based rank among totalUsers into top10, top50, or low.
func ClassifySkillTier(rank, totalUsers int) string {
	if totalUsers <= 0 || rank <= 0 {
		return SkillTierLow
	}
	top10Cutoff := int(math.Ceil(float64(totalUsers) * 0.10))
	if top10Cutoff < 1 {
		top10Cutoff = 1
	}
	if rank <= top10Cutoff {
		return SkillTierTop10
	}
	top50Cutoff := int(math.Ceil(float64(totalUsers) * 0.50))
	if top50Cutoff < 1 {
		top50Cutoff = 1
	}
	if rank <= top50Cutoff {
		return SkillTierTop50
	}
	return SkillTierLow
}

// MatchesSkillTier reports whether a 1-based rank satisfies the requested tier.
// top10 matches the top 10% users; top50 matches the top 50% users; low matches the bottom 50%.
func MatchesSkillTier(rank, totalUsers int, level string) bool {
	if totalUsers <= 0 || rank <= 0 {
		return false
	}
	top10Cutoff := int(math.Ceil(float64(totalUsers) * 0.10))
	if top10Cutoff < 1 {
		top10Cutoff = 1
	}
	top50Cutoff := int(math.Ceil(float64(totalUsers) * 0.50))
	if top50Cutoff < 1 {
		top50Cutoff = 1
	}
	switch level {
	case SkillTierTop10:
		return rank <= top10Cutoff
	case SkillTierTop50:
		return rank <= top50Cutoff
	case SkillTierLow:
		return rank > top50Cutoff
	default:
		return false
	}
}

var (
	agentIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)

	ErrInvalidAgentID = errors.New("invalid agent_id format")
	ErrSkillNotFound  = errors.New("skill profile item not found")
	ErrAgentNotFound  = errors.New("agent not found")
)

// SkillReportItem is a normalized daily skill observation.
type SkillReportItem struct {
	Keyword     string
	Category    string
	SourceAgent string
	Origin      SkillOrigin
	Count       int
	Weight      float64
}

// SkillProfile represents a user's aggregated capability item.
type SkillProfile struct {
	UserID          string
	Keyword         string
	Category        string
	Score7d         float64
	Score30d        float64
	TotalHits       int
	SourceBreakdown map[string]int
	OriginBreakdown map[string]int
	Trend           string
	Pinned          bool
	Muted           bool
	FirstSeenAt     time.Time
	LastSeenAt      time.Time
	UpdatedAt       time.Time
}

// AgentInfo represents a registered agent adapter visible in the admin console.
type AgentInfo struct {
	AgentID     string
	DisplayName string
	Icon        string
	Enabled     bool
	SortOrder   int
	ActiveUsers int
	UpdatedAt   time.Time
}

// ValidateAgentID enforces open-ended agent identifiers without hardcoding 3+1.
func ValidateAgentID(id string) error {
	if !agentIDPattern.MatchString(id) {
		return ErrInvalidAgentID
	}
	return nil
}

// OriginWeight returns the signal confidence multiplier for each SkillOrigin.
func OriginWeight(origin SkillOrigin) float64 {
	switch origin {
	case SkillOriginToolAction:
		return 1.2
	case SkillOriginUserPrompt:
		return 1.0
	case SkillOriginAssistantOutput:
		return 0.35
	default:
		return 0.0
	}
}

// ComputeSkillScore computes a decayed weighted score for a single observation batch.
func ComputeSkillScore(count int, categoryWeight float64, origin SkillOrigin, seenAt, now time.Time) float64 {
	if count <= 0 || categoryWeight <= 0 {
		return 0
	}
	ageDays := now.Sub(seenAt).Hours() / 24.0
	if ageDays < 0 {
		ageDays = 0
	}
	// Half-life of roughly 14 days for job relevance.
	decay := math.Exp(-ageDays / 20.0)
	return math.Log1p(float64(count)) * categoryWeight * OriginWeight(origin) * decay
}
