package biz_test

import (
	"math"
	"testing"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

func TestOriginWeightOrdering(t *testing.T) {
	toolW := biz.OriginWeight(biz.SkillOriginToolAction)
	userW := biz.OriginWeight(biz.SkillOriginUserPrompt)
	llmW := biz.OriginWeight(biz.SkillOriginAssistantOutput)

	if !(toolW > userW && userW > llmW && llmW > 0) {
		t.Fatalf("expected tool(%v) > user(%v) > llm(%v) > 0", toolW, userW, llmW)
	}
}

func TestValidateAgentID(t *testing.T) {
	valid := []string{"claude", "codex", "antigravity", "workbuddy", "cursor", "gemini-cli", "my_agent_2"}
	for _, id := range valid {
		if err := biz.ValidateAgentID(id); err != nil {
			t.Errorf("expected agent_id %q to be valid, got %v", id, err)
		}
	}

	invalid := []string{"", "A", "Claude", "1agent", "bad space", "agent/slash"}
	for _, id := range invalid {
		if err := biz.ValidateAgentID(id); err == nil {
			t.Errorf("expected agent_id %q to be invalid", id)
		}
	}
}

func TestComputeSkillScoreDecaysOverTime(t *testing.T) {
	now := time.Now().UTC()
	recent := biz.ComputeSkillScore(10, 1.2, biz.SkillOriginToolAction, now, now)
	older := biz.ComputeSkillScore(10, 1.2, biz.SkillOriginToolAction, now.Add(-14*24*time.Hour), now)

	if !(recent > older) {
		t.Fatalf("expected recent score (%f) > older score (%f)", recent, older)
	}
	if math.IsNaN(recent) || math.IsInf(recent, 0) {
		t.Fatalf("score must be finite, got %f", recent)
	}
}

func TestSkillTierClassificationAndMatching(t *testing.T) {
	// 10 users: top10 = rank 1, top50 = rank 1..5, low = rank 6..10.
	if got := biz.ClassifySkillTier(1, 10); got != biz.SkillTierTop10 {
		t.Fatalf("rank 1/10 want top10, got %s", got)
	}
	if got := biz.ClassifySkillTier(2, 10); got != biz.SkillTierTop50 {
		t.Fatalf("rank 2/10 want top50, got %s", got)
	}
	if got := biz.ClassifySkillTier(6, 10); got != biz.SkillTierLow {
		t.Fatalf("rank 6/10 want low, got %s", got)
	}

	if !biz.MatchesSkillTier(1, 10, biz.SkillTierTop10) {
		t.Fatalf("rank 1/10 should match top10")
	}
	if !biz.MatchesSkillTier(1, 10, biz.SkillTierTop50) {
		t.Fatalf("rank 1/10 should match top50")
	}
	if biz.MatchesSkillTier(6, 10, biz.SkillTierTop50) {
		t.Fatalf("rank 6/10 should not match top50")
	}
	if !biz.MatchesSkillTier(6, 10, biz.SkillTierLow) {
		t.Fatalf("rank 6/10 should match low")
	}

	// Single user: rank 1/1 matches top10 and top50, not low.
	if !biz.MatchesSkillTier(1, 1, biz.SkillTierTop10) || !biz.MatchesSkillTier(1, 1, biz.SkillTierTop50) || biz.MatchesSkillTier(1, 1, biz.SkillTierLow) {
		t.Fatalf("unexpected tier matching for single user")
	}
}
