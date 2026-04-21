package output

import (
	"io"
	"os"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/udaken/go-ccusage/internal/types"
)

// Mode selects full vs compact column set.
type Mode int

const (
	ModeFull Mode = iota
	ModeCompact
)

// Totals sums across a slice of rows.
type Totals struct {
	InputTokens         int
	OutputTokens        int
	CacheCreationTokens int
	CacheReadTokens     int
	TotalCost           float64
}

// TotalTokens returns the all-four-buckets sum.
func (t Totals) TotalTokens() int {
	return t.InputTokens + t.OutputTokens + t.CacheCreationTokens + t.CacheReadTokens
}

// WriteDailyTable renders the daily report.
func WriteDailyTable(w io.Writer, rows []types.DailyUsage, mode Mode, breakdown bool) {
	t := newTable(w)
	t.SetTitle("Claude Code Token Usage Report - Daily")
	writeHeader(t, "Date", mode, false)

	var tot Totals
	for _, r := range rows {
		appendRow(t, r.Date, r.ModelsUsed, types.TokenCounts{
			InputTokens:              r.InputTokens,
			OutputTokens:             r.OutputTokens,
			CacheCreationInputTokens: r.CacheCreationTokens,
			CacheReadInputTokens:     r.CacheReadTokens,
		}, r.TotalCost, mode, "")
		if breakdown {
			appendBreakdownRows(t, r.Date, r.ModelBreakdowns, mode)
		}
		tot.InputTokens += r.InputTokens
		tot.OutputTokens += r.OutputTokens
		tot.CacheCreationTokens += r.CacheCreationTokens
		tot.CacheReadTokens += r.CacheReadTokens
		tot.TotalCost += r.TotalCost
	}
	appendTotals(t, tot, mode, false)
	t.Render()
}

// WriteMonthlyTable renders the monthly report.
func WriteMonthlyTable(w io.Writer, rows []types.MonthlyUsage, mode Mode, breakdown bool) {
	t := newTable(w)
	t.SetTitle("Claude Code Token Usage Report - Monthly")
	writeHeader(t, "Month", mode, false)

	var tot Totals
	for _, r := range rows {
		appendRow(t, r.Month, r.ModelsUsed, types.TokenCounts{
			InputTokens:              r.InputTokens,
			OutputTokens:             r.OutputTokens,
			CacheCreationInputTokens: r.CacheCreationTokens,
			CacheReadInputTokens:     r.CacheReadTokens,
		}, r.TotalCost, mode, "")
		if breakdown {
			appendBreakdownRows(t, r.Month, r.ModelBreakdowns, mode)
		}
		tot.InputTokens += r.InputTokens
		tot.OutputTokens += r.OutputTokens
		tot.CacheCreationTokens += r.CacheCreationTokens
		tot.CacheReadTokens += r.CacheReadTokens
		tot.TotalCost += r.TotalCost
	}
	appendTotals(t, tot, mode, false)
	t.Render()
}

// WriteSessionTable renders the per-session report.
func WriteSessionTable(w io.Writer, rows []types.SessionUsage, mode Mode, breakdown bool) {
	t := newTable(w)
	t.SetTitle("Claude Code Token Usage Report - By Session")
	writeHeader(t, "Session", mode, true)

	var tot Totals
	for _, r := range rows {
		short := shortSession(r.SessionID)
		appendRow(t, short, r.ModelsUsed, types.TokenCounts{
			InputTokens:              r.InputTokens,
			OutputTokens:             r.OutputTokens,
			CacheCreationInputTokens: r.CacheCreationTokens,
			CacheReadInputTokens:     r.CacheReadTokens,
		}, r.TotalCost, mode, r.LastActivity)
		if breakdown {
			appendBreakdownRows(t, short, r.ModelBreakdowns, mode)
		}
		tot.InputTokens += r.InputTokens
		tot.OutputTokens += r.OutputTokens
		tot.CacheCreationTokens += r.CacheCreationTokens
		tot.CacheReadTokens += r.CacheReadTokens
		tot.TotalCost += r.TotalCost
	}
	appendTotals(t, tot, mode, true)
	t.Render()
}

func newTable(w io.Writer) table.Writer {
	if w == nil {
		w = os.Stdout
	}
	t := table.NewWriter()
	t.SetOutputMirror(w)
	t.SetStyle(table.StyleRounded)
	return t
}

func writeHeader(t table.Writer, first string, mode Mode, lastActivity bool) {
	var row table.Row
	if mode == ModeCompact {
		row = table.Row{first, "Models", "Input", "Output", "Cost (USD)"}
	} else {
		row = table.Row{first, "Models", "Input", "Output", "Cache Create", "Cache Read", "Total Tokens", "Cost (USD)"}
	}
	if lastActivity {
		row = append(row, "Last Activity")
	}
	t.AppendHeader(row)
}

func appendRow(t table.Writer, first string, models []string, tc types.TokenCounts, cost float64, mode Mode, lastActivity string) {
	var row table.Row
	if mode == ModeCompact {
		row = table.Row{first, JoinModels(models), FormatNumber(tc.InputTokens), FormatNumber(tc.OutputTokens), FormatCurrency(cost)}
	} else {
		row = table.Row{first, JoinModels(models),
			FormatNumber(tc.InputTokens),
			FormatNumber(tc.OutputTokens),
			FormatNumber(tc.CacheCreationInputTokens),
			FormatNumber(tc.CacheReadInputTokens),
			FormatNumber(tc.TotalTokens()),
			FormatCurrency(cost)}
	}
	if lastActivity != "" {
		row = append(row, lastActivity)
	}
	t.AppendRow(row)
}

func appendBreakdownRows(t table.Writer, first string, br []types.ModelBreakdown, mode Mode) {
	for _, b := range br {
		var row table.Row
		if mode == ModeCompact {
			row = table.Row{first + "  └─", b.ModelName, FormatNumber(b.InputTokens), FormatNumber(b.OutputTokens), FormatCurrency(b.Cost)}
		} else {
			total := b.InputTokens + b.OutputTokens + b.CacheCreationTokens + b.CacheReadTokens
			row = table.Row{first + "  └─", b.ModelName,
				FormatNumber(b.InputTokens),
				FormatNumber(b.OutputTokens),
				FormatNumber(b.CacheCreationTokens),
				FormatNumber(b.CacheReadTokens),
				FormatNumber(total),
				FormatCurrency(b.Cost)}
		}
		t.AppendRow(row)
	}
}

func appendTotals(t table.Writer, tot Totals, mode Mode, lastActivity bool) {
	label := text.FgYellow.Sprint("Total")
	var row table.Row
	if mode == ModeCompact {
		row = table.Row{label, "", FormatNumber(tot.InputTokens), FormatNumber(tot.OutputTokens), FormatCurrency(tot.TotalCost)}
	} else {
		row = table.Row{label, "",
			FormatNumber(tot.InputTokens),
			FormatNumber(tot.OutputTokens),
			FormatNumber(tot.CacheCreationTokens),
			FormatNumber(tot.CacheReadTokens),
			FormatNumber(tot.TotalTokens()),
			FormatCurrency(tot.TotalCost)}
	}
	if lastActivity {
		row = append(row, "")
	}
	t.AppendFooter(row)
}

func shortSession(id string) string {
	parts := splitByDash(id)
	if len(parts) <= 2 {
		return id
	}
	return parts[len(parts)-2] + "-" + parts[len(parts)-1]
}

func splitByDash(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '-' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}
