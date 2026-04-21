package aggregate

import (
	"sort"
	"time"

	"github.com/udaken/go-ccusage/internal/dateutil"
	"github.com/udaken/go-ccusage/internal/types"
)

// Daily groups entries by YYYY-MM-DD (in the given timezone).
// If groupByProject, the result includes one row per (date, project).
func Daily(entries []types.LoadedEntry, loc *time.Location, groupByProject bool, order types.SortOrder) []types.DailyUsage {
	type bucket struct {
		date, project string
		tc            types.TokenCounts
		cost          float64
		models        map[string]*types.ModelBreakdown
	}
	buckets := map[string]*bucket{}

	for _, e := range entries {
		date := dateutil.FormatDate(e.Timestamp, loc)
		proj := ""
		if groupByProject {
			proj = e.Project
		}
		key := date + "\x00" + proj
		b, ok := buckets[key]
		if !ok {
			b = &bucket{date: date, project: proj, models: map[string]*types.ModelBreakdown{}}
			buckets[key] = b
		}
		addEntry(b.models, e)
		b.tc.InputTokens += e.InputTokens
		b.tc.OutputTokens += e.OutputTokens
		b.tc.CacheCreationInputTokens += e.CacheCreationInputTokens
		b.tc.CacheReadInputTokens += e.CacheReadInputTokens
		b.cost += e.CostUSD
	}

	out := make([]types.DailyUsage, 0, len(buckets))
	for _, b := range buckets {
		bd, mu := flattenBreakdowns(b.models)
		out = append(out, types.DailyUsage{
			Date:                b.date,
			Project:             b.project,
			InputTokens:         b.tc.InputTokens,
			OutputTokens:        b.tc.OutputTokens,
			CacheCreationTokens: b.tc.CacheCreationInputTokens,
			CacheReadTokens:     b.tc.CacheReadInputTokens,
			TotalCost:           b.cost,
			ModelsUsed:          mu,
			ModelBreakdowns:     bd,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].Project < out[j].Project
		}
		if order == types.SortAsc {
			return out[i].Date < out[j].Date
		}
		return out[i].Date > out[j].Date
	})
	return out
}

// Monthly groups entries by YYYY-MM.
func Monthly(entries []types.LoadedEntry, loc *time.Location, groupByProject bool, order types.SortOrder) []types.MonthlyUsage {
	type bucket struct {
		month, project string
		tc             types.TokenCounts
		cost           float64
		models         map[string]*types.ModelBreakdown
	}
	buckets := map[string]*bucket{}

	for _, e := range entries {
		m := dateutil.FormatMonth(e.Timestamp, loc)
		proj := ""
		if groupByProject {
			proj = e.Project
		}
		key := m + "\x00" + proj
		b, ok := buckets[key]
		if !ok {
			b = &bucket{month: m, project: proj, models: map[string]*types.ModelBreakdown{}}
			buckets[key] = b
		}
		addEntry(b.models, e)
		b.tc.InputTokens += e.InputTokens
		b.tc.OutputTokens += e.OutputTokens
		b.tc.CacheCreationInputTokens += e.CacheCreationInputTokens
		b.tc.CacheReadInputTokens += e.CacheReadInputTokens
		b.cost += e.CostUSD
	}

	out := make([]types.MonthlyUsage, 0, len(buckets))
	for _, b := range buckets {
		bd, mu := flattenBreakdowns(b.models)
		out = append(out, types.MonthlyUsage{
			Month:               b.month,
			Project:             b.project,
			InputTokens:         b.tc.InputTokens,
			OutputTokens:        b.tc.OutputTokens,
			CacheCreationTokens: b.tc.CacheCreationInputTokens,
			CacheReadTokens:     b.tc.CacheReadInputTokens,
			TotalCost:           b.cost,
			ModelsUsed:          mu,
			ModelBreakdowns:     bd,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Month == out[j].Month {
			return out[i].Project < out[j].Project
		}
		if order == types.SortAsc {
			return out[i].Month < out[j].Month
		}
		return out[i].Month > out[j].Month
	})
	return out
}

// Sessions groups entries by (project, sessionId).
func Sessions(entries []types.LoadedEntry, loc *time.Location, order types.SortOrder) []types.SessionUsage {
	type bucket struct {
		project, sessionID string
		tc                 types.TokenCounts
		cost               float64
		models             map[string]*types.ModelBreakdown
		versions           map[string]struct{}
		last               time.Time
	}
	buckets := map[string]*bucket{}

	for _, e := range entries {
		if e.SessionID == "" {
			continue
		}
		key := e.Project + "\x00" + e.SessionID
		b, ok := buckets[key]
		if !ok {
			b = &bucket{
				project:   e.Project,
				sessionID: e.SessionID,
				models:    map[string]*types.ModelBreakdown{},
				versions:  map[string]struct{}{},
			}
			buckets[key] = b
		}
		addEntry(b.models, e)
		b.tc.InputTokens += e.InputTokens
		b.tc.OutputTokens += e.OutputTokens
		b.tc.CacheCreationInputTokens += e.CacheCreationInputTokens
		b.tc.CacheReadInputTokens += e.CacheReadInputTokens
		b.cost += e.CostUSD
		if e.Version != "" {
			b.versions[e.Version] = struct{}{}
		}
		if e.Timestamp.After(b.last) {
			b.last = e.Timestamp
		}
	}

	out := make([]types.SessionUsage, 0, len(buckets))
	for _, b := range buckets {
		bd, mu := flattenBreakdowns(b.models)
		vs := make([]string, 0, len(b.versions))
		for v := range b.versions {
			vs = append(vs, v)
		}
		sort.Strings(vs)
		out = append(out, types.SessionUsage{
			SessionID:           b.sessionID,
			ProjectPath:         b.project,
			InputTokens:         b.tc.InputTokens,
			OutputTokens:        b.tc.OutputTokens,
			CacheCreationTokens: b.tc.CacheCreationInputTokens,
			CacheReadTokens:     b.tc.CacheReadInputTokens,
			TotalCost:           b.cost,
			LastActivity:        dateutil.FormatDate(b.last, loc),
			Versions:            vs,
			ModelsUsed:          mu,
			ModelBreakdowns:     bd,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].LastActivity == out[j].LastActivity {
			return out[i].SessionID < out[j].SessionID
		}
		if order == types.SortAsc {
			return out[i].LastActivity < out[j].LastActivity
		}
		return out[i].LastActivity > out[j].LastActivity
	})
	return out
}

func addEntry(m map[string]*types.ModelBreakdown, e types.LoadedEntry) {
	name := e.Model
	if name == "" {
		return
	}
	mb, ok := m[name]
	if !ok {
		mb = &types.ModelBreakdown{ModelName: name}
		m[name] = mb
	}
	mb.InputTokens += e.InputTokens
	mb.OutputTokens += e.OutputTokens
	mb.CacheCreationTokens += e.CacheCreationInputTokens
	mb.CacheReadTokens += e.CacheReadInputTokens
	mb.Cost += e.CostUSD
}

func flattenBreakdowns(m map[string]*types.ModelBreakdown) ([]types.ModelBreakdown, []string) {
	bd := make([]types.ModelBreakdown, 0, len(m))
	for _, v := range m {
		bd = append(bd, *v)
	}
	sort.Slice(bd, func(i, j int) bool { return bd[i].Cost > bd[j].Cost })
	mu := make([]string, len(bd))
	for i, b := range bd {
		mu[i] = b.ModelName
	}
	sort.Strings(mu)
	return bd, mu
}
