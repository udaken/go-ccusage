package cli

import (
	"encoding/json"
	"os"

	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/aggregate"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/output"
	"github.com/udaken/go-ccusage/internal/types"
)

func newMonthlyCmd() *cobra.Command {
	var flags SharedFlags

	cmd := &cobra.Command{
		Use:   "monthly",
		Short: "Show monthly aggregated token usage",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := flags.Validate(); err != nil {
				return err
			}
			opts, loc, err := flags.BuildLoaderOptions("")
			if err != nil {
				return err
			}
			entries, err := loader.LoadAll(opts)
			if err != nil {
				return err
			}
			rows := aggregate.Monthly(entries, loc, false, flags.SortType())

			if flags.JSON {
				tot := summarizeMonthly(rows)
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{"monthly": rows, "totals": tot})
			}
			output.WriteMonthlyTable(os.Stdout, rows, tableMode(flags.Compact), flags.Breakdown)
			return nil
		},
	}
	AttachShared(cmd, &flags, true, false)
	return cmd
}

func summarizeMonthly(rows []types.MonthlyUsage) map[string]any {
	var in, outT, cc, cr int
	var cost float64
	for _, r := range rows {
		in += r.InputTokens
		outT += r.OutputTokens
		cc += r.CacheCreationTokens
		cr += r.CacheReadTokens
		cost += r.TotalCost
	}
	return map[string]any{
		"inputTokens":         in,
		"outputTokens":        outT,
		"cacheCreationTokens": cc,
		"cacheReadTokens":     cr,
		"totalTokens":         in + outT + cc + cr,
		"totalCost":           cost,
	}
}
