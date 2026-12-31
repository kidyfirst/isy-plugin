package biz_test

import (
	"testing"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

func TestScoreJobMatchRanksRelevantSkillsHigher(t *testing.T) {
	now := time.Now().UTC()
	profile := []biz.SkillProfile{
		{Keyword: "go", Score30d: 8.0},
		{Keyword: "kratos", Score30d: 6.0},
		{Keyword: "grpc", Score30d: 5.0},
	}

	goJob := &biz.Job{
		Title:       "Senior Go / Kratos Backend Engineer",
		Tags:        []string{"go", "kratos", "grpc", "redis"},
		PublishedAt: now,
	}
	iosJob := &biz.Job{
		Title:       "iOS SwiftUI Engineer",
		Tags:        []string{"swift", "ios"},
		PublishedAt: now,
	}

	goMatch := biz.ScoreJobMatch(profile, goJob, now)
	iosMatch := biz.ScoreJobMatch(profile, iosJob, now)

	if !(goMatch.Score > iosMatch.Score) {
		t.Fatalf("expected go job score (%f) > ios job score (%f)", goMatch.Score, iosMatch.Score)
	}
	if len(goMatch.MatchedKeywords) != 3 {
		t.Fatalf("expected 3 matched keywords, got %v", goMatch.MatchedKeywords)
	}
	if len(goMatch.MissingKeywords) != 1 || goMatch.MissingKeywords[0] != "redis" {
		t.Fatalf("expected missing keyword [redis], got %v", goMatch.MissingKeywords)
	}
}
