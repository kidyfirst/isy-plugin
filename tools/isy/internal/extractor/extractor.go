// Package extractor maps transient text into normalized, privacy-safe skill hits.
package extractor

import (
	"strings"
)

// SkillHit is a privacy-safe skill observation without raw prompt or code content.
type SkillHit struct {
	Keyword  string `json:"keyword"`
	Category string `json:"category"`
	Origin   string `json:"origin"` // user_prompt | tool_action | assistant_output
	Count    int    `json:"count"`
	Weight   float64 `json:"weight"`
}

type dictEntry struct {
	keyword  string
	category string
	weight   float64
	terms    []string
}

// Extractor performs alias-normalized keyword matching strictly in memory.
type Extractor struct {
	entries []dictEntry
}

// NewDefault returns an Extractor seeded with the default canonical dictionary.
func NewDefault() *Extractor {
	return &Extractor{
		entries: []dictEntry{
			{keyword: "go", category: "lang", weight: 1.2, terms: []string{"golang", "go语言", "go"}},
			{keyword: "typescript", category: "lang", weight: 1.1, terms: []string{"typescript", "ts"}},
			{keyword: "python", category: "lang", weight: 1.1, terms: []string{"python", "py"}},
			{keyword: "rust", category: "lang", weight: 1.2, terms: []string{"rust", "rs"}},
			{keyword: "kratos", category: "framework", weight: 1.4, terms: []string{"go-kratos", "kratos"}},
			{keyword: "react", category: "framework", weight: 1.2, terms: []string{"reactjs", "react19", "react"}},
			{keyword: "nextjs", category: "framework", weight: 1.2, terms: []string{"next.js", "nextjs"}},
			{keyword: "grpc", category: "framework", weight: 1.3, terms: []string{"grpc", "protobuf", "proto3"}},
			{keyword: "kubernetes", category: "infra", weight: 1.4, terms: []string{"kubernetes", "k8s", "kube"}},
			{keyword: "docker", category: "infra", weight: 1.0, terms: []string{"dockerfile", "docker"}},
			{keyword: "postgresql", category: "db", weight: 1.2, terms: []string{"postgresql", "postgres", "pg"}},
			{keyword: "redis", category: "db", weight: 1.1, terms: []string{"redis"}},
			{keyword: "sqlite", category: "db", weight: 1.0, terms: []string{"sqlite"}},
			{keyword: "llm-rag", category: "ai", weight: 1.4, terms: []string{"llm-rag", "rag", "vector-db"}},
			{keyword: "agent", category: "ai", weight: 1.3, terms: []string{"ai-agent", "mcp", "agent"}},
			{keyword: "git", category: "tool", weight: 0.4, terms: []string{"git"}},
			{keyword: "bash", category: "tool", weight: 0.4, terms: []string{"bash", "zsh", "shell"}},
		},
	}
}

// ExtractText tokenizes text in memory, normalizes aliases, and returns deduplicated SkillHits.
func (e *Extractor) ExtractText(origin, text string) []SkillHit {
	lower := strings.ToLower(text)
	hits := make([]SkillHit, 0)
	for _, entry := range e.entries {
		count := 0
		for _, term := range entry.terms {
			if containsToken(lower, term) {
				count++
			}
		}
		if count > 0 {
			hits = append(hits, SkillHit{
				Keyword:  entry.keyword,
				Category: entry.category,
				Origin:   origin,
				Count:    count,
				Weight:   entry.weight,
			})
		}
	}
	return hits
}

func containsToken(text, token string) bool {
	if len(token) <= 2 {
		fields := strings.FieldsFunc(text, func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.')
		})
		for _, f := range fields {
			if f == token {
				return true
			}
		}
		return false
	}
	return strings.Contains(text, token)
}
