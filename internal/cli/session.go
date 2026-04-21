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

func newSessionCmd() *cobra.Command {
	var flags SharedFlags
	var id string

	cmd := &cobra.Command{
		Use:   "session",
		Short: "Show usage grouped by conversation session",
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
			rows := aggregate.Sessions(entries, loc, flags.SortType())
			if id != "" {
				var filtered []types.SessionUsage
				for _, r := range rows {
					if r.SessionID == id {
						filtered = append(filtered, r)
					}
				}
				rows = filtered
			}

			if flags.JSON {
				tot := summarizeSessions(rows)
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{"sessions": rows, "totals": tot})
			}
			output.WriteSessionTable(os.Stdout, rows, tableMode(flags.Compact), flags.Breakdown)
			return nil
		},
	}
	AttachShared(cmd, &flags, false, false)
	cmd.Flags().StringVarP(&id, "id", "i", "", "Load usage for a specific session ID")
	return cmd
}

func summarizeSessions(rows []types.SessionUsage) map[string]any {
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
