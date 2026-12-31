package extractor_test

import (
	"testing"

	"github.com/atreus-go/tools/isy/internal/extractor"
)

func TestExtractNormalizesAliasesAndTagsOrigin(t *testing.T) {
	ext := extractor.NewDefault()

	hits := ext.ExtractText("user_prompt", "We are migrating from golang to k8s with postgres and go-kratos")
	found := make(map[string]extractor.SkillHit)
	for _, h := range hits {
		found[h.Keyword] = h
		if h.Origin != "user_prompt" {
			t.Errorf("expected origin user_prompt, got %q", h.Origin)
		}
	}

	for _, want := range []string{"go", "kubernetes", "postgresql", "kratos"} {
		if _, ok := found[want]; !ok {
			t.Errorf("expected normalized keyword %q in hits: %+v", want, hits)
		}
	}

	llmHits := ext.ExtractText("assistant_output", "Consider using rust and redis")
	for _, h := range llmHits {
		if h.Origin != "assistant_output" {
			t.Errorf("expected origin assistant_output, got %q", h.Origin)
		}
	}
}
