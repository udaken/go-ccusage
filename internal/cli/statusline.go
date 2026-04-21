package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/blocks"
	"github.com/udaken/go-ccusage/internal/dateutil"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/pricing"
	"github.com/udaken/go-ccusage/internal/types"
)

// statuslineHook mirrors the Claude Code statusline stdin protocol.
type statuslineHook struct {
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	CWD            string `json:"cwd"`
	Model          struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
	Version string `json:"version,omitempty"`
	Cost    *struct {
		TotalCostUSD       float64 `json:"total_cost_usd"`
		TotalDurationMs    int64   `json:"total_duration_ms,omitempty"`
		TotalAPIDurationMs int64   `json:"total_api_duration_ms,omitempty"`
		TotalLinesAdded    int     `json:"total_lines_added,omitempty"`
		TotalLinesRemoved  int     `json:"total_lines_removed,omitempty"`
	} `json:"cost,omitempty"`
	ContextWindow *struct {
		TotalInputTokens  int `json:"total_input_tokens"`
		TotalOutputTokens int `json:"total_output_tokens,omitempty"`
		ContextWindowSize int `json:"context_window_size"`
	} `json:"context_window,omitempty"`
}

func newStatuslineCmd() *cobra.Command {
	var offline bool
	var costSource string
	var lowThreshold, medThreshold int
	var timezone string

	cmd := &cobra.Command{
		Use:   "statusline",
		Short: "Render a single-line status for Claude Code",
		RunE: func(cmd *cobra.Command, args []string) error {
			if lowThreshold >= medThreshold {
				return fmt.Errorf("--context-low-threshold must be < --context-medium-threshold")
			}
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintln(os.Stdout, "❌ Error reading input")
				os.Exit(1)
			}
			if len(data) == 0 {
				fmt.Fprintln(os.Stdout, "❌ No input provided")
				os.Exit(1)
			}
			var hook statuslineHook
			if err := json.Unmarshal(data, &hook); err != nil {
				fmt.Fprintf(os.Stdout, "❌ Invalid input format: %v\n", err)
				os.Exit(1)
			}

			line, err := buildStatusline(hook, offline, costSource, lowThreshold, medThreshold, timezone)
			if err != nil {
				fmt.Fprintln(os.Stdout, "❌ Error generating status")
				os.Exit(1)
			}
			fmt.Fprintln(os.Stdout, line)
			return nil
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", true, "Use cached pricing")
	cmd.Flags().StringVar(&costSource, "cost-source", "auto", "auto|ccusage|cc|both")
	cmd.Flags().IntVar(&lowThreshold, "context-low-threshold", 50, "Low context-usage threshold %")
	cmd.Flags().IntVar(&medThreshold, "context-medium-threshold", 80, "Medium context-usage threshold %")
	cmd.Flags().StringVar(&timezone, "timezone", "", "IANA timezone")
	return cmd
}

func buildStatusline(hook statuslineHook, offline bool, costSource string, low, med int, tz string) (string, error) {
	loc, err := dateutil.LoadLocation(tz)
	if err != nil {
		return "", err
	}

	pf := pricing.New(offline)
	entries, err := loader.LoadAll(loader.Options{
		Mode:     types.CostModeAuto,
		Offline:  offline,
		Pricing:  pf,
		Timezone: loc,
	})
	if err != nil {
		return "", err
	}

	now := time.Now()
	today := dateutil.FormatDate(now, loc)
	var todayCost, sessionCost float64
	for _, e := range entries {
		if dateutil.FormatDate(e.Timestamp, loc) == today {
			todayCost += e.CostUSD
		}
		if hook.SessionID != "" && e.SessionID == hook.SessionID {
			sessionCost += e.CostUSD
		}
	}

	// ccusage-computed session cost wins unless hook.Cost present & cost-source prefers cc.
	var sessionDisplay string
	hookCost := 0.0
	if hook.Cost != nil {
		hookCost = hook.Cost.TotalCostUSD
	}
	switch costSource {
	case "cc":
		sessionDisplay = formatUSD(hookCost)
	case "both":
		sessionDisplay = fmt.Sprintf("(%s cc / %s ccusage)", formatUSD(hookCost), formatUSD(sessionCost))
	case "ccusage":
		sessionDisplay = formatUSD(sessionCost)
	default: // auto: prefer our computed if >0 else hook
		if sessionCost > 0 {
			sessionDisplay = formatUSD(sessionCost)
		} else if hookCost > 0 {
			sessionDisplay = formatUSD(hookCost)
		} else {
			sessionDisplay = "N/A"
		}
	}

	bs := blocks.Identify(entries, now)
	var active *types.SessionBlock
	for i := range bs {
		if bs[i].IsActive {
			active = &bs[i]
			break
		}
	}

	blockInfo := "No active block"
	burnInfo := ""
	if active != nil {
		rem := active.EndTime.Sub(now)
		hrs := int(rem.Hours())
		mins := int(rem.Minutes()) - hrs*60
		if mins < 0 {
			mins = 0
		}
		blockInfo = fmt.Sprintf("%s block (%dh %dm left)", formatUSD(active.CostUSD), hrs, mins)
		if active.BurnRate != nil {
			rate := active.BurnRate.TokensPerMinuteForIndicator
			tag := "🟢 Normal"
			switch {
			case rate >= 5000:
				tag = "🚨 High"
			case rate >= 2000:
				tag = "⚠️ Moderate"
			}
			burnInfo = fmt.Sprintf(" | 🔥 %s/hr %s", formatUSD(active.BurnRate.CostPerHour), tag)
		}
	}

	contextInfo := "N/A"
	if hook.ContextWindow != nil && hook.ContextWindow.ContextWindowSize > 0 {
		toks := hook.ContextWindow.TotalInputTokens
		pct := int(float64(toks) / float64(hook.ContextWindow.ContextWindowSize) * 100)
		contextInfo = fmt.Sprintf("%s (%d%%)", formatInt(toks), pct)
	}

	modelName := hook.Model.DisplayName
	if modelName == "" {
		modelName = hook.Model.ID
	}
	if modelName == "" {
		modelName = "Claude"
	}

	return fmt.Sprintf("🤖 %s | 💰 %s session / %s today / %s%s | 🧠 %s",
		modelName, sessionDisplay, formatUSD(todayCost), blockInfo, burnInfo, contextInfo), nil
}

func formatUSD(v float64) string {
	return fmt.Sprintf("$%.2f", v)
}

func formatInt(n int) string {
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(r))
	}
	return string(out)
}
