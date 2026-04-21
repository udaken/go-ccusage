package loader

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"time"

	"github.com/udaken/go-ccusage/internal/pricing"
	"github.com/udaken/go-ccusage/internal/types"
)

// Options drives the loader.
type Options struct {
	Since         string // YYYYMMDD (optional)
	Until         string // YYYYMMDD (optional)
	Mode          types.CostMode
	Offline       bool
	ProjectFilter string // only keep this project
	Pricing       pricing.Fetcher
	Timezone      *time.Location
}

// LoadAll reads every Claude Code JSONL file under discovered paths, validates,
// dedupes by `${message.id}:${requestId}`, sorts by timestamp ascending, and
// returns normalized entries with cost attached.
func LoadAll(opts Options) ([]types.LoadedEntry, error) {
	paths, err := ClaudePaths()
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, nil
	}
	if opts.Pricing == nil {
		opts.Pricing = pricing.NewNoop()
	}

	seen := make(map[string]struct{})
	var all []types.LoadedEntry

	for _, cp := range paths {
		files, err := FindJSONLFiles(cp)
		if err != nil {
			return nil, err
		}
		// Sort files by earliest timestamp so older data is deduped first.
		files = sortFilesByEarliestTimestamp(files)

		for _, f := range files {
			project := ExtractProject(f)
			if opts.ProjectFilter != "" && project != opts.ProjectFilter {
				continue
			}
			entries, err := readFile(f, project, seen, opts)
			if err != nil {
				return nil, err
			}
			all = append(all, entries...)
		}
	}

	sort.Slice(all, func(i, j int) bool {
		return all[i].Timestamp.Before(all[j].Timestamp)
	})
	return all, nil
}

func readFile(path, project string, seen map[string]struct{}, opts Options) ([]types.LoadedEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var out []types.LoadedEntry
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var raw types.RawUsageEntry
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}
		if raw.Timestamp == "" {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, raw.Timestamp)
		if err != nil {
			continue
		}

		// Dedup by message.id:requestId
		if raw.Message.ID != "" && raw.RequestID != "" {
			key := raw.Message.ID + ":" + raw.RequestID
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
		}

		// Date-range filter.
		if opts.Since != "" || opts.Until != "" {
			ymd := ts.In(tzOrUTC(opts.Timezone)).Format("2006-01-02")
			key := ymd[:4] + ymd[5:7] + ymd[8:10]
			if opts.Since != "" && key < opts.Since {
				continue
			}
			if opts.Until != "" && key > opts.Until {
				continue
			}
		}

		rawModel := raw.Message.Model
		// Skip synthetic / missing models in aggregations — still keep entry if cost present.
		if rawModel == "<synthetic>" {
			continue
		}
		if rawModel == "" && raw.CostUSD == nil {
			continue
		}

		displayModel := rawModel
		if raw.Message.Usage.Speed == "fast" && rawModel != "" {
			displayModel = rawModel + "-fast"
		}

		cost := computeCost(raw, rawModel, opts)

		out = append(out, types.LoadedEntry{
			Timestamp:                ts,
			Model:                    displayModel,
			RawModel:                 rawModel,
			Speed:                    raw.Message.Usage.Speed,
			InputTokens:              raw.Message.Usage.InputTokens,
			OutputTokens:             raw.Message.Usage.OutputTokens,
			CacheCreationInputTokens: raw.Message.Usage.CacheCreationInputTokens,
			CacheReadInputTokens:     raw.Message.Usage.CacheReadInputTokens,
			CostUSD:                  cost,
			Project:                  project,
			SessionID:                raw.SessionID,
			Version:                  raw.Version,
		})
	}
	return out, sc.Err()
}

func computeCost(raw types.RawUsageEntry, model string, opts Options) float64 {
	switch opts.Mode {
	case types.CostModeDisplay:
		if raw.CostUSD != nil {
			return *raw.CostUSD
		}
		return 0
	case types.CostModeCalculate:
		if model == "" {
			return 0
		}
		return opts.Pricing.Calculate(model, raw.Message.Usage)
	default: // auto (or unset)
		if raw.CostUSD != nil {
			return *raw.CostUSD
		}
		if model == "" {
			return 0
		}
		return opts.Pricing.Calculate(model, raw.Message.Usage)
	}
}

func tzOrUTC(loc *time.Location) *time.Location {
	if loc == nil {
		return time.UTC
	}
	return loc
}

// sortFilesByEarliestTimestamp scans each file for its earliest valid timestamp
// and sorts ascending. Files without a timestamp go last.
func sortFilesByEarliestTimestamp(files []string) []string {
	type item struct {
		path string
		ts   time.Time
		ok   bool
	}
	items := make([]item, len(files))
	for i, f := range files {
		ts, ok := earliestTimestamp(f)
		items[i] = item{f, ts, ok}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.ok && !b.ok {
			return true
		}
		if !a.ok && b.ok {
			return false
		}
		if !a.ok && !b.ok {
			return a.path < b.path
		}
		return a.ts.Before(b.ts)
	})
	out := make([]string, len(files))
	for i, it := range items {
		out[i] = it.path
	}
	return out
}

func earliestTimestamp(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var best time.Time
	found := false
	for sc.Scan() {
		var h struct {
			Timestamp string `json:"timestamp"`
		}
		if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
			continue
		}
		if h.Timestamp == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, h.Timestamp)
		if err != nil {
			continue
		}
		if !found || t.Before(best) {
			best = t
			found = true
		}
	}
	return best, found
}
