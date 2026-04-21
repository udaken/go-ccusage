package blocks

import (
	"math"
	"sort"
	"time"

	"github.com/udaken/go-ccusage/internal/types"
)

// SessionDuration is the ccusage 5-hour billing window.
const SessionDuration = 5 * time.Hour

// Identify groups ordered entries into 5h session blocks, emitting gap blocks
// when the inter-entry gap exceeds 5h.
func Identify(entries []types.LoadedEntry, now time.Time) []types.SessionBlock {
	if len(entries) == 0 {
		return nil
	}
	sorted := make([]types.LoadedEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Timestamp.Before(sorted[j].Timestamp)
	})

	var out []types.SessionBlock
	var cur []types.LoadedEntry
	var curStart time.Time

	flush := func() {
		if len(cur) == 0 {
			return
		}
		out = append(out, buildBlock(curStart, cur, now))
	}

	for i, e := range sorted {
		if i == 0 {
			curStart = floorToHourUTC(e.Timestamp)
			cur = append(cur, e)
			continue
		}
		last := sorted[i-1]
		sinceStart := e.Timestamp.Sub(curStart)
		sinceLast := e.Timestamp.Sub(last.Timestamp)

		if sinceStart > SessionDuration || sinceLast > SessionDuration {
			// close current
			flush()
			cur = nil
			// gap
			if sinceLast > SessionDuration {
				gapStart := last.Timestamp.Add(SessionDuration)
				out = append(out, types.SessionBlock{
					ID:        "gap-" + gapStart.UTC().Format(time.RFC3339Nano),
					StartTime: gapStart,
					EndTime:   e.Timestamp,
					IsGap:     true,
					Models:    []string{},
				})
			}
			curStart = floorToHourUTC(e.Timestamp)
			cur = append(cur, e)
		} else {
			cur = append(cur, e)
		}
	}
	flush()
	return out
}

// FilterRecent keeps blocks whose start is within the recent window OR that are active.
func FilterRecent(in []types.SessionBlock, now time.Time, window time.Duration) []types.SessionBlock {
	threshold := now.Add(-window)
	out := make([]types.SessionBlock, 0, len(in))
	for _, b := range in {
		if b.IsActive || !b.StartTime.Before(threshold) {
			out = append(out, b)
		}
	}
	return out
}

func floorToHourUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), u.Hour(), 0, 0, 0, time.UTC)
}

func buildBlock(start time.Time, entries []types.LoadedEntry, now time.Time) types.SessionBlock {
	last := entries[len(entries)-1].Timestamp
	actual := last
	end := start.Add(SessionDuration)

	var tc types.TokenCounts
	var cost float64
	seen := map[string]struct{}{}
	var models []string
	for _, e := range entries {
		tc.InputTokens += e.InputTokens
		tc.OutputTokens += e.OutputTokens
		tc.CacheCreationInputTokens += e.CacheCreationInputTokens
		tc.CacheReadInputTokens += e.CacheReadInputTokens
		cost += e.CostUSD
		if e.Model == "" {
			continue
		}
		if _, ok := seen[e.Model]; !ok {
			seen[e.Model] = struct{}{}
			models = append(models, e.Model)
		}
	}

	active := now.Sub(actual) < SessionDuration && now.Before(end)

	blk := types.SessionBlock{
		ID:            start.UTC().Format(time.RFC3339Nano),
		StartTime:     start,
		EndTime:       end,
		ActualEndTime: &actual,
		IsActive:      active,
		Entries:       entries,
		TokenCounts:   tc,
		CostUSD:       cost,
		Models:        models,
	}

	if active {
		if br := burnRate(entries); br != nil {
			blk.BurnRate = br
			blk.Projection = project(blk, *br, now)
		}
	}

	return blk
}

func burnRate(entries []types.LoadedEntry) *types.BurnRate {
	if len(entries) < 2 {
		return nil
	}
	first := entries[0].Timestamp
	last := entries[len(entries)-1].Timestamp
	durMin := last.Sub(first).Minutes()
	if durMin <= 0 {
		return nil
	}
	var totalToks, ioToks int
	var totalCost float64
	for _, e := range entries {
		totalToks += e.InputTokens + e.OutputTokens + e.CacheCreationInputTokens + e.CacheReadInputTokens
		ioToks += e.InputTokens + e.OutputTokens
		totalCost += e.CostUSD
	}
	return &types.BurnRate{
		TokensPerMinute:             float64(totalToks) / durMin,
		TokensPerMinuteForIndicator: float64(ioToks) / durMin,
		CostPerHour:                 (totalCost / durMin) * 60,
	}
}

func project(blk types.SessionBlock, br types.BurnRate, now time.Time) *types.Projection {
	remainingMin := blk.EndTime.Sub(now).Minutes()
	if remainingMin < 0 {
		remainingMin = 0
	}
	addToks := br.TokensPerMinute * remainingMin
	addCost := (br.CostPerHour / 60) * remainingMin
	cur := blk.TokenCounts.TotalTokens()
	return &types.Projection{
		TotalTokens:      int(math.Round(float64(cur) + addToks)),
		TotalCost:        math.Round((blk.CostUSD+addCost)*100) / 100,
		RemainingMinutes: int(math.Round(remainingMin)),
	}
}
