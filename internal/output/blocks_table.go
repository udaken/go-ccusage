package output

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/udaken/go-ccusage/internal/types"
)

// WriteBlocksTable renders the 5-hour billing blocks report.
// tokenLimit > 0 enables the % column.
func WriteBlocksTable(w io.Writer, blocks []types.SessionBlock, tokenLimit int, loc *time.Location) {
	t := newTable(w)
	t.SetTitle("Claude Code Token Usage Report - 5-hour Billing Blocks")

	headers := table.Row{"Block Start", "Duration/Status", "Models", "Tokens"}
	if tokenLimit > 0 {
		headers = append(headers, "%")
	}
	headers = append(headers, "Cost (USD)")
	t.AppendHeader(headers)

	for _, b := range blocks {
		if b.IsGap {
			row := table.Row{
				b.StartTime.In(loc).Format("2006-01-02 15:04"),
				text.FgHiBlack.Sprint("gap"),
				"-", "-",
			}
			if tokenLimit > 0 {
				row = append(row, "-")
			}
			row = append(row, "-")
			t.AppendRow(row)
			continue
		}

		status := b.EndTime.Sub(b.StartTime).Round(time.Minute).String()
		if b.IsActive {
			status = text.FgGreen.Sprint("ACTIVE")
		}
		tokens := b.TokenCounts.TotalTokens()

		row := table.Row{
			b.StartTime.In(loc).Format("2006-01-02 15:04"),
			status,
			JoinModels(b.Models),
			FormatNumber(tokens),
		}
		if tokenLimit > 0 {
			pct := float64(tokens) / float64(tokenLimit) * 100
			row = append(row, fmt.Sprintf("%.1f%%", pct))
		}
		row = append(row, FormatCurrency(b.CostUSD))
		t.AppendRow(row)

		if b.IsActive && b.Projection != nil {
			remRow := table.Row{
				"  └─ REMAINING", text.FgBlue.Sprintf("%dm", b.Projection.RemainingMinutes), "", "",
			}
			projRow := table.Row{
				"  └─ PROJECTED",
				text.FgYellow.Sprint("projection"),
				"",
				FormatNumber(b.Projection.TotalTokens),
			}
			if tokenLimit > 0 {
				pct := float64(b.Projection.TotalTokens) / float64(tokenLimit) * 100
				remRow = append(remRow, "")
				projRow = append(projRow, fmt.Sprintf("%.1f%%", pct))
			}
			remRow = append(remRow, "")
			projRow = append(projRow, FormatCurrency(b.Projection.TotalCost))
			t.AppendRow(remRow)
			t.AppendRow(projRow)
		}
	}

	t.Render()
}

// WriteActiveBlockDetail renders a detailed status box for a single active block.
func WriteActiveBlockDetail(w io.Writer, b types.SessionBlock, tokenLimit int, loc *time.Location) {
	var sb strings.Builder
	sb.WriteString("=== Current Session Block Status ===\n")
	sb.WriteString(fmt.Sprintf("Started:   %s\n", b.StartTime.In(loc).Format("2006-01-02 15:04 MST")))
	sb.WriteString(fmt.Sprintf("Ends:      %s\n", b.EndTime.In(loc).Format("2006-01-02 15:04 MST")))
	if b.ActualEndTime != nil {
		sb.WriteString(fmt.Sprintf("Last msg:  %s\n", b.ActualEndTime.In(loc).Format("2006-01-02 15:04:05 MST")))
	}
	sb.WriteString("\n--- Current Usage ---\n")
	sb.WriteString(fmt.Sprintf("Input:          %s\n", FormatNumber(b.TokenCounts.InputTokens)))
	sb.WriteString(fmt.Sprintf("Output:         %s\n", FormatNumber(b.TokenCounts.OutputTokens)))
	sb.WriteString(fmt.Sprintf("Cache create:   %s\n", FormatNumber(b.TokenCounts.CacheCreationInputTokens)))
	sb.WriteString(fmt.Sprintf("Cache read:     %s\n", FormatNumber(b.TokenCounts.CacheReadInputTokens)))
	sb.WriteString(fmt.Sprintf("Total tokens:   %s\n", FormatNumber(b.TokenCounts.TotalTokens())))
	sb.WriteString(fmt.Sprintf("Cost:           %s\n", FormatCurrency(b.CostUSD)))
	sb.WriteString(fmt.Sprintf("Models:         %s\n", JoinModels(b.Models)))

	if b.BurnRate != nil {
		sb.WriteString("\n--- Burn Rate ---\n")
		sb.WriteString(fmt.Sprintf("Tokens / min:   %.1f\n", b.BurnRate.TokensPerMinute))
		sb.WriteString(fmt.Sprintf("Cost / hour:    %s\n", FormatCurrency(b.BurnRate.CostPerHour)))
	}
	if b.Projection != nil {
		sb.WriteString("\n--- Projected Usage ---\n")
		sb.WriteString(fmt.Sprintf("Total tokens:   %s\n", FormatNumber(b.Projection.TotalTokens)))
		sb.WriteString(fmt.Sprintf("Total cost:     %s\n", FormatCurrency(b.Projection.TotalCost)))
		sb.WriteString(fmt.Sprintf("Remaining:      %d min\n", b.Projection.RemainingMinutes))
	}
	if tokenLimit > 0 {
		sb.WriteString("\n--- Token Limit Status ---\n")
		pct := float64(b.TokenCounts.TotalTokens()) / float64(tokenLimit) * 100
		sb.WriteString(fmt.Sprintf("Limit:          %s\n", FormatNumber(tokenLimit)))
		sb.WriteString(fmt.Sprintf("Used:           %.1f%%\n", pct))
		if b.Projection != nil {
			ppct := float64(b.Projection.TotalTokens) / float64(tokenLimit) * 100
			sb.WriteString(fmt.Sprintf("Projected:      %.1f%%\n", ppct))
		}
	}
	fmt.Fprint(w, sb.String())
}
