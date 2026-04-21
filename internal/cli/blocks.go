package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/blocks"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/output"
	"github.com/udaken/go-ccusage/internal/types"
)

const defaultRecentDays = 3

func newBlocksCmd() *cobra.Command {
	var flags SharedFlags
	var active bool
	var recent bool
	var tokenLimitStr string
	var sessionHours int

	cmd := &cobra.Command{
		Use:   "blocks",
		Short: "Show 5-hour billing blocks",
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
			now := time.Now()
			bs := blocks.Identify(entries, now)

			if recent {
				bs = blocks.FilterRecent(bs, now, time.Duration(defaultRecentDays)*24*time.Hour)
			}

			tokenLimit := resolveTokenLimit(tokenLimitStr, bs)

			if active {
				var only []types.SessionBlock
				for _, b := range bs {
					if b.IsActive {
						only = append(only, b)
					}
				}
				bs = only
			}

			if flags.JSON {
				if len(bs) == 0 {
					if active {
						return jsonTo(map[string]any{"blocks": []any{}, "message": "No active block"})
					}
					return jsonTo(map[string]any{"blocks": []any{}})
				}
				return jsonTo(map[string]any{"blocks": blocksToJSON(bs, tokenLimit)})
			}

			if active && len(bs) == 1 {
				output.WriteActiveBlockDetail(os.Stdout, bs[0], tokenLimit, loc)
				return nil
			}

			output.WriteBlocksTable(os.Stdout, bs, tokenLimit, loc)
			return nil
		},
	}
	AttachShared(cmd, &flags, true, false)
	cmd.Flags().BoolVarP(&active, "active", "a", false, "Show only the active block")
	cmd.Flags().BoolVarP(&recent, "recent", "r", false, "Only show recent blocks")
	cmd.Flags().StringVarP(&tokenLimitStr, "token-limit", "t", "", "Token limit (number or 'max')")
	cmd.Flags().IntVarP(&sessionHours, "session-length", "n", 5, "Session block length (hours)")
	return cmd
}

func resolveTokenLimit(s string, bs []types.SessionBlock) int {
	if s == "" {
		return 0
	}
	if s == "max" {
		max := 0
		for _, b := range bs {
			if b.IsActive || b.IsGap {
				continue
			}
			if t := b.TokenCounts.TotalTokens(); t > max {
				max = t
			}
		}
		return max
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func blocksToJSON(bs []types.SessionBlock, tokenLimit int) []any {
	out := make([]any, 0, len(bs))
	for _, b := range bs {
		tokens := b.TokenCounts.TotalTokens()
		obj := map[string]any{
			"id":            b.ID,
			"startTime":     b.StartTime,
			"endTime":       b.EndTime,
			"actualEndTime": b.ActualEndTime,
			"isActive":      b.IsActive,
			"isGap":         b.IsGap,
			"entries":       len(b.Entries),
			"tokenCounts":   b.TokenCounts,
			"totalTokens":   tokens,
			"costUSD":       b.CostUSD,
			"models":        b.Models,
			"burnRate":      b.BurnRate,
			"projection":    b.Projection,
		}
		if tokenLimit > 0 {
			pu := tokens
			if b.Projection != nil {
				pu = b.Projection.TotalTokens
			}
			pct := float64(pu) / float64(tokenLimit) * 100
			status := "ok"
			if pct > 100 {
				status = "exceeds"
			} else if pct > 80 {
				status = "warning"
			}
			obj["tokenLimitStatus"] = map[string]any{
				"limit":          tokenLimit,
				"projectedUsage": pu,
				"percentUsed":    pct,
				"status":         status,
			}
		}
		if b.UsageLimitResetTime != nil {
			obj["usageLimitResetTime"] = b.UsageLimitResetTime
		}
		out = append(out, obj)
	}
	return out
}

func jsonTo(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

var _ = fmt.Sprint
