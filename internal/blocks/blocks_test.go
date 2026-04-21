package blocks

import (
	"testing"
	"time"

	"github.com/udaken/go-ccusage/internal/types"
)

func mkEntry(ts string, in, out int, model string) types.LoadedEntry {
	t, _ := time.Parse(time.RFC3339, ts)
	return types.LoadedEntry{Timestamp: t, InputTokens: in, OutputTokens: out, Model: model, CostUSD: 0.01}
}

func TestIdentify_SingleBlock(t *testing.T) {
	entries := []types.LoadedEntry{
		mkEntry("2026-04-20T10:00:00Z", 100, 50, "claude-opus"),
		mkEntry("2026-04-20T11:30:00Z", 100, 50, "claude-opus"),
		mkEntry("2026-04-20T12:45:00Z", 100, 50, "claude-opus"),
	}
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	out := Identify(entries, now)
	if len(out) != 1 {
		t.Fatalf("expected 1 block, got %d", len(out))
	}
	b := out[0]
	if b.IsGap {
		t.Error("block should not be a gap")
	}
	if b.StartTime.Hour() != 10 || b.StartTime.Minute() != 0 {
		t.Errorf("block start not floored to hour: %v", b.StartTime)
	}
	if b.TokenCounts.InputTokens != 300 {
		t.Errorf("input tokens = %d, want 300", b.TokenCounts.InputTokens)
	}
}

func TestIdentify_SplitAfter5h(t *testing.T) {
	entries := []types.LoadedEntry{
		mkEntry("2026-04-20T10:00:00Z", 100, 50, "m"),
		mkEntry("2026-04-20T14:00:00Z", 100, 50, "m"),
		// 3h later is within 5h of last, but 6h later from block start — triggers split
		mkEntry("2026-04-20T16:30:00Z", 100, 50, "m"),
	}
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	out := Identify(entries, now)
	nonGap := 0
	for _, b := range out {
		if !b.IsGap {
			nonGap++
		}
	}
	if nonGap != 2 {
		t.Fatalf("expected 2 non-gap blocks, got %d", nonGap)
	}
}

func TestIdentify_GapBlock(t *testing.T) {
	entries := []types.LoadedEntry{
		mkEntry("2026-04-20T10:00:00Z", 100, 50, "m"),
		// >5h gap → gap block emitted
		mkEntry("2026-04-20T18:00:00Z", 100, 50, "m"),
	}
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	out := Identify(entries, now)
	foundGap := false
	for _, b := range out {
		if b.IsGap {
			foundGap = true
		}
	}
	if !foundGap {
		t.Fatal("expected a gap block")
	}
}

func TestIdentify_ActiveFlag(t *testing.T) {
	// Last entry 30 min ago, now within block window → active.
	lastTs := time.Now().UTC().Add(-30 * time.Minute)
	blockStart := lastTs.Add(-1 * time.Hour)
	entries := []types.LoadedEntry{
		{Timestamp: blockStart, InputTokens: 100, OutputTokens: 50, Model: "m", CostUSD: 0.01},
		{Timestamp: lastTs, InputTokens: 100, OutputTokens: 50, Model: "m", CostUSD: 0.01},
	}
	out := Identify(entries, time.Now().UTC())
	if len(out) != 1 || !out[0].IsActive {
		t.Fatalf("expected one active block, got %+v", out)
	}
	if out[0].BurnRate == nil {
		t.Error("active block should have burn rate")
	}
	if out[0].Projection == nil {
		t.Error("active block should have projection")
	}
}

func TestFilterRecent(t *testing.T) {
	now := time.Now().UTC()
	blocks := []types.SessionBlock{
		{StartTime: now.Add(-10 * 24 * time.Hour), IsActive: false},
		{StartTime: now.Add(-2 * 24 * time.Hour), IsActive: false},
		{StartTime: now.Add(-10 * 24 * time.Hour), IsActive: true},
	}
	out := FilterRecent(blocks, now, 3*24*time.Hour)
	if len(out) != 2 {
		t.Fatalf("expected 2 blocks (recent + active), got %d", len(out))
	}
}
