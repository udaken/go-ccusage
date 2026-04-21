package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/aggregate"
	"github.com/udaken/go-ccusage/internal/dateutil"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/output"
	"github.com/udaken/go-ccusage/internal/types"
)

func newDailyCmd() *cobra.Command {
	var flags SharedFlags
	var project string
	var instances bool

	cmd := &cobra.Command{
		Use:   "daily",
		Short: "Show daily token usage and costs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := flags.Validate(); err != nil {
				return err
			}
			opts, loc, err := flags.BuildLoaderOptions(project)
			if err != nil {
				return err
			}
			_ = loc
			entries, err := loader.LoadAll(opts)
			if err != nil {
				return err
			}
			rows := aggregate.Daily(entries, loc, instances, flags.SortType())

			if flags.JSON {
				return writeDailyJSON(rows, instances)
			}
			output.WriteDailyTable(os.Stdout, rows, tableMode(flags.Compact), flags.Breakdown)
			return nil
		},
	}

	AttachShared(cmd, &flags, true, false)
	cmd.Flags().BoolVarP(&instances, "instances", "i", false, "Group by project")
	cmd.Flags().StringVarP(&project, "project", "p", "", "Filter to a specific project")
	_ = dateutil.DefaultLocale
	return cmd
}

func writeDailyJSON(rows []types.DailyUsage, instances bool) error {
	tot := summarizeDaily(rows)
	out := map[string]any{}
	if instances {
		projects := map[string][]types.DailyUsage{}
		for _, r := range rows {
			projects[r.Project] = append(projects[r.Project], r)
		}
		out["projects"] = projects
	} else {
		out["daily"] = rows
	}
	out["totals"] = tot
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func summarizeDaily(rows []types.DailyUsage) map[string]any {
	var in, outT, cc, cr, total int
	var cost float64
	for _, r := range rows {
		in += r.InputTokens
		outT += r.OutputTokens
		cc += r.CacheCreationTokens
		cr += r.CacheReadTokens
		cost += r.TotalCost
	}
	total = in + outT + cc + cr
	return map[string]any{
		"inputTokens":         in,
		"outputTokens":        outT,
		"cacheCreationTokens": cc,
		"cacheReadTokens":     cr,
		"totalTokens":         total,
		"totalCost":           cost,
	}
}

func tableMode(compact bool) output.Mode {
	if compact {
		return output.ModeCompact
	}
	return output.ModeFull
}

// ensure fmt import doesn't get removed; used for future debug paths.
var _ = fmt.Sprint
