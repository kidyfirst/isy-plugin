package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

type skillRepo struct {
	data *Data
}

// NewSkillRepo returns a biz.SkillRepo implementation backed by SQLite.
func NewSkillRepo(data *Data) biz.SkillRepo {
	return &skillRepo{data: data}
}

func (r *skillRepo) UpsertDailyReport(ctx context.Context, userID, deviceID, reportDate string, items []biz.SkillReportItem) (int64, int, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, time.Time{}, err
	}
	now := time.Now().UTC()
	tx, err := r.data.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()

	agentSet := make(map[string]struct{})
	totalHits := 0
	for _, it := range items {
		agentSet[it.SourceAgent] = struct{}{}
		totalHits += it.Count
	}
	agents := make([]string, 0, len(agentSet))
	for a := range agentSet {
		agents = append(agents, a)
	}
	sort.Strings(agents)
	agentsJSON, _ := json.Marshal(agents)

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO skill_reports (user_id, device_id, report_date, source_agents, total_hits, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_id, device_id, report_date) DO UPDATE SET
		 source_agents = excluded.source_agents, total_hits = excluded.total_hits, updated_at = excluded.updated_at`,
		userID, deviceID, reportDate, string(agentsJSON), totalHits, now, now,
	); err != nil {
		return 0, 0, time.Time{}, err
	}

	var reportID int64
	if err := tx.QueryRowContext(
		ctx,
		`SELECT id FROM skill_reports WHERE user_id = ? AND device_id = ? AND report_date = ?`,
		userID, deviceID, reportDate,
	).Scan(&reportID); err != nil {
		return 0, 0, time.Time{}, err
	}

	for _, it := range items {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO skill_report_items (report_id, user_id, report_date, keyword, category, source_agent, origin, hit_count, weight)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (report_id, keyword, source_agent, origin) DO UPDATE SET
			 hit_count = excluded.hit_count, weight = excluded.weight`,
			reportID, userID, reportDate, it.Keyword, it.Category, it.SourceAgent, string(it.Origin), it.Count, it.Weight,
		); err != nil {
			return 0, 0, time.Time{}, err
		}

		var score7d, score30d float64
		var prevHits int
		var srcRaw, origRaw string
		var firstSeen time.Time
		err := tx.QueryRowContext(
			ctx,
			`SELECT score_7d, score_30d, total_hits, source_breakdown, origin_breakdown, first_seen_at
			 FROM skill_profiles WHERE user_id = ? AND keyword = ?`,
			userID, it.Keyword,
		).Scan(&score7d, &score30d, &prevHits, &srcRaw, &origRaw, &firstSeen)

		srcMap := map[string]int{}
		origMap := map[string]int{}
		if err == nil {
			_ = json.Unmarshal([]byte(srcRaw), &srcMap)
			_ = json.Unmarshal([]byte(origRaw), &origMap)
		} else if errors.Is(err, sql.ErrNoRows) {
			firstSeen = now
		} else {
			return 0, 0, time.Time{}, err
		}

		delta := biz.ComputeSkillScore(it.Count, it.Weight, it.Origin, now, now)
		score7d += delta
		score30d += delta
		prevHits += it.Count
		srcMap[it.SourceAgent] += it.Count
		origMap[string(it.Origin)] += it.Count
		newSrc, _ := json.Marshal(srcMap)
		newOrig, _ := json.Marshal(origMap)

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO skill_profiles
			 (user_id, keyword, category, score_7d, score_30d, total_hits, source_breakdown, origin_breakdown, trend, first_seen_at, last_seen_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'up', ?, ?, ?)
			 ON CONFLICT (user_id, keyword) DO UPDATE SET
			 category = excluded.category, score_7d = excluded.score_7d, score_30d = excluded.score_30d,
			 total_hits = excluded.total_hits, source_breakdown = excluded.source_breakdown,
			 origin_breakdown = excluded.origin_breakdown, trend = 'up', last_seen_at = excluded.last_seen_at, updated_at = excluded.updated_at`,
			userID, it.Keyword, it.Category, score7d, score30d, prevHits, string(newSrc), string(newOrig), firstSeen, now, now,
		); err != nil {
			return 0, 0, time.Time{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, time.Time{}, err
	}
	return reportID, len(items), now, nil
}

func (r *skillRepo) ListProfile(ctx context.Context, userID string, _ int, originFilter, agentFilter string) ([]biz.SkillProfile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT user_id, keyword, category, score_7d, score_30d, total_hits, source_breakdown, origin_breakdown, trend, pinned, muted, first_seen_at, last_seen_at, updated_at
		 FROM skill_profiles WHERE user_id = ?
		 ORDER BY pinned DESC, score_30d DESC, keyword ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]biz.SkillProfile, 0)
	for rows.Next() {
		var sp biz.SkillProfile
		var srcRaw, origRaw string
		if err := rows.Scan(&sp.UserID, &sp.Keyword, &sp.Category, &sp.Score7d, &sp.Score30d, &sp.TotalHits, &srcRaw, &origRaw, &sp.Trend, &sp.Pinned, &sp.Muted, &sp.FirstSeenAt, &sp.LastSeenAt, &sp.UpdatedAt); err != nil {
			return nil, err
		}
		sp.SourceBreakdown = map[string]int{}
		sp.OriginBreakdown = map[string]int{}
		_ = json.Unmarshal([]byte(srcRaw), &sp.SourceBreakdown)
		_ = json.Unmarshal([]byte(origRaw), &sp.OriginBreakdown)
		if originFilter != "" && sp.OriginBreakdown[originFilter] == 0 {
			continue
		}
		if agentFilter != "" && sp.SourceBreakdown[agentFilter] == 0 {
			continue
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (r *skillRepo) UpdateSkillFlags(ctx context.Context, userID, keyword string, pinned, muted *bool) (*biz.SkillProfile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	profiles, err := r.ListProfile(ctx, userID, 30, "", "")
	if err != nil {
		return nil, err
	}
	var current *biz.SkillProfile
	for i := range profiles {
		if profiles[i].Keyword == keyword {
			current = &profiles[i]
			break
		}
	}
	if current == nil {
		return nil, biz.ErrSkillNotFound
	}
	if pinned != nil {
		current.Pinned = *pinned
	}
	if muted != nil {
		current.Muted = *muted
	}
	current.UpdatedAt = time.Now().UTC()
	if _, err := r.data.db.ExecContext(
		ctx,
		`UPDATE skill_profiles SET pinned = ?, muted = ?, updated_at = ? WHERE user_id = ? AND keyword = ?`,
		current.Pinned, current.Muted, current.UpdatedAt, userID, keyword,
	); err != nil {
		return nil, err
	}
	return current, nil
}

func (r *skillRepo) ListUserReports(ctx context.Context, userID string, opt biz.ListOption) ([]biz.SkillReportSnapshot, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := r.data.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM skill_reports WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.data.db.QueryContext(
		ctx,
		`SELECT id, user_id, device_id, report_date, source_agents, total_hits, updated_at
		 FROM skill_reports WHERE user_id = ? ORDER BY report_date DESC, id DESC LIMIT ? OFFSET ?`,
		userID, opt.Limit, opt.Offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]biz.SkillReportSnapshot, 0)
	for rows.Next() {
		var rep biz.SkillReportSnapshot
		var agentsRaw string
		if err := rows.Scan(&rep.ReportID, &rep.UserID, &rep.DeviceID, &rep.ReportDate, &agentsRaw, &rep.TotalHits, &rep.UpdatedAt); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal([]byte(agentsRaw), &rep.SourceAgents)
		out = append(out, rep)
	}
	return out, total, rows.Err()
}

func (r *skillRepo) ListAgents(ctx context.Context, includeDisabled bool) ([]biz.AgentInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT agent_id, display_name, icon, enabled, sort_order, updated_at FROM agent_registry`
	if !includeDisabled {
		query += ` WHERE enabled = 1`
	}
	query += ` ORDER BY sort_order ASC, agent_id ASC`
	rows, err := r.data.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]biz.AgentInfo, 0)
	for rows.Next() {
		var a biz.AgentInfo
		if err := rows.Scan(&a.AgentID, &a.DisplayName, &a.Icon, &a.Enabled, &a.SortOrder, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *skillRepo) UpsertAgent(ctx context.Context, agent *biz.AgentInfo) (*biz.AgentInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if _, err := r.data.db.ExecContext(
		ctx,
		`INSERT INTO agent_registry (agent_id, display_name, icon, enabled, sort_order, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (agent_id) DO UPDATE SET
		 display_name = excluded.display_name, icon = excluded.icon, enabled = excluded.enabled,
		 sort_order = excluded.sort_order, updated_at = excluded.updated_at`,
		agent.AgentID, agent.DisplayName, agent.Icon, agent.Enabled, agent.SortOrder, now,
	); err != nil {
		return nil, err
	}
	res := *agent
	res.UpdatedAt = now
	return &res, nil
}

func (r *skillRepo) ListExistingSkills(ctx context.Context, query string) ([]biz.ExistingSkillOption, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sqlText := `SELECT keyword, category, COUNT(DISTINCT user_id) AS user_count, COALESCE(SUM(total_hits), 0) AS total_hits
		FROM skill_profiles
		WHERE muted = 0`
	var args []any
	if query != "" {
		sqlText += ` AND LOWER(keyword) LIKE ?`
		args = append(args, "%"+query+"%")
	}
	sqlText += ` GROUP BY keyword, category ORDER BY user_count DESC, total_hits DESC, keyword ASC`

	rows, err := r.data.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]biz.ExistingSkillOption, 0)
	for rows.Next() {
		var opt biz.ExistingSkillOption
		if err := rows.Scan(&opt.Keyword, &opt.Category, &opt.UserCount, &opt.TotalHits); err != nil {
			return nil, err
		}
		out = append(out, opt)
	}
	return out, rows.Err()
}

func (r *skillRepo) FilterUsersBySkills(ctx context.Context, filters []biz.SkillLevelFilter, opt biz.ListOption) ([]biz.FilteredUserItem, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	// Deduplicate by keyword (latest level wins).
	dedup := make([]biz.SkillLevelFilter, 0, len(filters))
	idxByKeyword := make(map[string]int, len(filters))
	for _, f := range filters {
		if idx, ok := idxByKeyword[f.Keyword]; ok {
			dedup[idx] = f
			continue
		}
		idxByKeyword[f.Keyword] = len(dedup)
		dedup = append(dedup, f)
	}

	// Collect matched user IDs and their skill hits.
	matchedByUser := make(map[string][]biz.MatchedSkillHit)
	var candidateIDs []string

	if len(dedup) == 0 {
		rows, err := r.data.db.QueryContext(ctx, `SELECT user_id FROM users ORDER BY updated_at DESC, user_id ASC`)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var uid string
			if err := rows.Scan(&uid); err != nil {
				_ = rows.Close()
				return nil, 0, err
			}
			candidateIDs = append(candidateIDs, uid)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		_ = rows.Close()
	} else {
		for i, f := range dedup {
			type rankedRow struct {
				userID    string
				totalHits int
			}
			rows, err := r.data.db.QueryContext(
				ctx,
				`SELECT user_id, total_hits
				 FROM skill_profiles
				 WHERE keyword = ? AND muted = 0
				 ORDER BY total_hits DESC, user_id ASC`,
				f.Keyword,
			)
			if err != nil {
				return nil, 0, err
			}
			ranked := make([]rankedRow, 0)
			for rows.Next() {
				var rr rankedRow
				if err := rows.Scan(&rr.userID, &rr.totalHits); err != nil {
					_ = rows.Close()
					return nil, 0, err
				}
				ranked = append(ranked, rr)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return nil, 0, err
			}
			_ = rows.Close()

			totalUsers := len(ranked)
			currentPass := make(map[string]biz.MatchedSkillHit)
			for idx, rr := range ranked {
				rank := idx + 1
				if !biz.MatchesSkillTier(rank, totalUsers, f.Level) {
					continue
				}
				currentPass[rr.userID] = biz.MatchedSkillHit{
					Keyword:    f.Keyword,
					TotalHits:  rr.totalHits,
					Level:      biz.ClassifySkillTier(rank, totalUsers),
					Rank:       rank,
					TotalUsers: totalUsers,
				}
			}

			if i == 0 {
				candidateIDs = make([]string, 0, len(currentPass))
				for uid, hit := range currentPass {
					candidateIDs = append(candidateIDs, uid)
					matchedByUser[uid] = append(matchedByUser[uid], hit)
				}
			} else {
				next := make([]string, 0, len(candidateIDs))
				for _, uid := range candidateIDs {
					hit, ok := currentPass[uid]
					if !ok {
						delete(matchedByUser, uid)
						continue
					}
					next = append(next, uid)
					matchedByUser[uid] = append(matchedByUser[uid], hit)
				}
				candidateIDs = next
			}
			if len(candidateIDs) == 0 {
				break
			}
		}

		// Sort deterministically by sum of matched hits DESC, then user_id ASC.
		sort.Slice(candidateIDs, func(i, j int) bool {
			var si, sj int
			for _, h := range matchedByUser[candidateIDs[i]] {
				si += h.TotalHits
			}
			for _, h := range matchedByUser[candidateIDs[j]] {
				sj += h.TotalHits
			}
			if si != sj {
				return si > sj
			}
			return candidateIDs[i] < candidateIDs[j]
		})
	}

	total := len(candidateIDs)
	if opt.Offset >= total {
		return []biz.FilteredUserItem{}, total, nil
	}
	end := opt.Offset + opt.Limit
	if end > total {
		end = total
	}
	pageIDs := candidateIDs[opt.Offset:end]

	out := make([]biz.FilteredUserItem, 0, len(pageIDs))
	for _, uid := range pageIDs {
		item := biz.FilteredUserItem{
			UserID:        uid,
			MatchedSkills: matchedByUser[uid],
		}
		var updatedAt time.Time
		err := r.data.db.QueryRowContext(
			ctx,
			`SELECT email, is_guest, updated_at FROM users WHERE user_id = ?`,
			uid,
		).Scan(&item.Email, &item.IsGuest, &updatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, 0, err
		}
		item.LastActiveAt = updatedAt

		if err := r.data.db.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM skill_profiles WHERE user_id = ? AND muted = 0`,
			uid,
		).Scan(&item.SkillCount); err != nil {
			return nil, 0, err
		}

		rows, err := r.data.db.QueryContext(
			ctx,
			`SELECT source_breakdown, last_seen_at FROM skill_profiles WHERE user_id = ? AND muted = 0`,
			uid,
		)
		if err != nil {
			return nil, 0, err
		}
		agentSet := make(map[string]struct{})
		for rows.Next() {
			var srcRaw string
			var seen time.Time
			if err := rows.Scan(&srcRaw, &seen); err != nil {
				_ = rows.Close()
				return nil, 0, err
			}
			if seen.After(item.LastActiveAt) {
				item.LastActiveAt = seen
			}
			srcMap := map[string]int{}
			_ = json.Unmarshal([]byte(srcRaw), &srcMap)
			for a, cnt := range srcMap {
				if cnt > 0 {
					agentSet[a] = struct{}{}
				}
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		_ = rows.Close()

		agents := make([]string, 0, len(agentSet))
		for a := range agentSet {
			agents = append(agents, a)
		}
		sort.Strings(agents)
		item.ActiveAgents = agents
		out = append(out, item)
	}
	return out, total, nil
}
