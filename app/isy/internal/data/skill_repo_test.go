package data_test

import (
	"context"
	"testing"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/app/isy/internal/data"
)

func TestSkillRepoTracksOriginAndOpenAgents(t *testing.T) {
	d, cleanup, err := data.OpenSQLite(":memory:", "../../../../deploy/sql/isy_init.sql")
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	repo := data.NewSkillRepo(d)
	ctx := context.Background()

	_, accepted, _, err := repo.UpsertDailyReport(ctx, "u-1", "dev-1", "2026-12-29", []biz.SkillReportItem{
		{Keyword: "go", Category: "lang", SourceAgent: "antigravity", Origin: biz.SkillOriginToolAction, Count: 4, Weight: 1.2},
		{Keyword: "go", Category: "lang", SourceAgent: "claude", Origin: biz.SkillOriginUserPrompt, Count: 2, Weight: 1.2},
		{Keyword: "rust", Category: "lang", SourceAgent: "gemini-cli", Origin: biz.SkillOriginAssistantOutput, Count: 3, Weight: 1.2},
	})
	if err != nil || accepted != 3 {
		t.Fatalf("UpsertDailyReport got accepted=%d err=%v", accepted, err)
	}

	profile, err := repo.ListProfile(ctx, "u-1", 30, "", "")
	if err != nil || len(profile) != 2 {
		t.Fatalf("expected 2 skills, got %+v err=%v", profile, err)
	}
	if profile[0].Keyword != "go" || profile[0].OriginBreakdown["tool_action"] != 4 || profile[0].OriginBreakdown["user_prompt"] != 2 {
		t.Fatalf("unexpected top profile item: %+v", profile[0])
	}

	if _, err := repo.UpsertAgent(ctx, &biz.AgentInfo{
		AgentID:     "gemini-cli",
		DisplayName: "Gemini CLI",
		Enabled:     true,
		SortOrder:   50,
	}); err != nil {
		t.Fatalf("UpsertAgent failed: %v", err)
	}
	agents, err := repo.ListAgents(ctx, false)
	if err != nil || len(agents) != 5 {
		t.Fatalf("expected 5 enabled agents (4 seeded + gemini-cli), got %d err=%v", len(agents), err)
	}
}

func TestSkillRepoListExistingAndFilterByTier(t *testing.T) {
	d, cleanup, err := data.OpenSQLite(":memory:", "../../../../deploy/sql/isy_init.sql")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer cleanup()

	repo := data.NewSkillRepo(d)
	ctx := context.Background()

	// Seed 4 users with go counts: u-1(40), u-2(30), u-3(20), u-4(10).
	// Also u-1 and u-2 have rust.
	reports := []struct {
		uid  string
		goN  int
		rust int
	}{
		{"u-1", 40, 15},
		{"u-2", 30, 5},
		{"u-3", 20, 0},
		{"u-4", 10, 0},
	}
	for _, r := range reports {
		items := []biz.SkillReportItem{
			{Keyword: "go", Category: "lang", SourceAgent: "claude", Origin: biz.SkillOriginToolAction, Count: r.goN, Weight: 1.0},
		}
		if r.rust > 0 {
			items = append(items, biz.SkillReportItem{
				Keyword: "rust", Category: "lang", SourceAgent: "codex", Origin: biz.SkillOriginUserPrompt, Count: r.rust, Weight: 1.0,
			})
		}
		if _, _, _, err := repo.UpsertDailyReport(ctx, r.uid, "dev-"+r.uid, "2026-12-30", items); err != nil {
			t.Fatalf("UpsertDailyReport %s: %v", r.uid, err)
		}
	}

	existing, err := repo.ListExistingSkills(ctx, "")
	if err != nil || len(existing) != 2 {
		t.Fatalf("expected 2 existing skills, got %+v err=%v", existing, err)
	}
	if existing[0].Keyword != "go" || existing[0].UserCount != 4 || existing[0].TotalHits != 100 {
		t.Fatalf("unexpected top existing skill: %+v", existing[0])
	}

	top10, total, err := repo.FilterUsersBySkills(ctx, []biz.SkillLevelFilter{{Keyword: "go", Level: biz.SkillTierTop10}}, biz.ResolveListOption(0, 10))
	if err != nil || total != 1 || top10[0].UserID != "u-1" {
		t.Fatalf("go top10 want u-1 only, got total=%d items=%+v err=%v", total, top10, err)
	}

	// AND filter: go top50 (u-1, u-2) AND rust top10 (u-1) -> only u-1.
	both, total, err := repo.FilterUsersBySkills(ctx, []biz.SkillLevelFilter{
		{Keyword: "go", Level: biz.SkillTierTop50},
		{Keyword: "rust", Level: biz.SkillTierTop10},
	}, biz.ResolveListOption(0, 10))
	if err != nil || total != 1 || both[0].UserID != "u-1" {
		t.Fatalf("AND filter want u-1, got total=%d items=%+v err=%v", total, both, err)
	}

	low, total, err := repo.FilterUsersBySkills(ctx, []biz.SkillLevelFilter{{Keyword: "go", Level: biz.SkillTierLow}}, biz.ResolveListOption(0, 10))
	if err != nil || total != 2 || len(low) != 2 {
		t.Fatalf("go low want 2 users (u-3, u-4), got total=%d items=%+v err=%v", total, low, err)
	}
}
