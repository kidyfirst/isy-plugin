package biz

import (
	"math"
	"strings"
	"time"
)

// Job represents a normalized job posting.
type Job struct {
	JobID       string
	Source      string
	ExternalID  string
	Title       string
	Company     string
	City        string
	Remote      bool
	SalaryMinK  int
	SalaryMaxK  int
	URL         string
	Description string
	Tags        []string
	Status      string
	PublishedAt time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// JobMatch captures the weighted relevance score between a user profile and a job.
type JobMatch struct {
	UserID          string
	Job             *Job
	Score           float64
	MatchedKeywords []string
	MissingKeywords []string
	FeedbackAction  string
	MatchedAt       time.Time
}

// ScoreJobMatch computes a 0-100 match score combining weighted skill coverage (70%),
// title hit bonus (15%), and publication freshness (15%).
func ScoreJobMatch(profile []SkillProfile, job *Job, now time.Time) JobMatch {
	skillScores := make(map[string]float64, len(profile))
	for _, item := range profile {
		if item.Muted {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(item.Keyword))
		score := item.Score30d
		if item.Pinned {
			score *= 1.25
		}
		skillScores[key] = score
	}

	titleLower := strings.ToLower(job.Title)
	matched := make([]string, 0, len(job.Tags))
	missing := make([]string, 0, len(job.Tags))
	var matchedScore float64
	var titleBonus float64

	for _, rawTag := range job.Tags {
		tag := strings.ToLower(strings.TrimSpace(rawTag))
		if tag == "" {
			continue
		}
		if w, ok := skillScores[tag]; ok && w > 0 {
			matched = append(matched, tag)
			matchedScore += w
			if strings.Contains(titleLower, tag) {
				titleBonus = 15.0
			}
		} else {
			missing = append(missing, tag)
		}
	}

	var coverage float64
	if len(job.Tags) > 0 {
		coverage = (float64(len(matched)) / float64(len(job.Tags))) * 70.0
	}

	ageDays := now.Sub(job.PublishedAt).Hours() / 24.0
	if ageDays < 0 {
		ageDays = 0
	}
	freshness := 15.0 * math.Exp(-ageDays/14.0)

	total := coverage + titleBonus + freshness
	if total > 100.0 {
		total = 100.0
	}

	return JobMatch{
		Job:             job,
		Score:           math.Round(total*100) / 100,
		MatchedKeywords: matched,
		MissingKeywords: missing,
		MatchedAt:       now,
	}
}
