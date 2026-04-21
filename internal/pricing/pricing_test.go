package pricing

import (
	"math"
	"testing"

	"github.com/udaken/go-ccusage/internal/types"
)

func ptr(f float64) *float64 { return &f }

func TestTieredCost_UnderThreshold(t *testing.T) {
	got := tieredCost(1000, ptr(3e-6), ptr(6e-6))
	want := 1000 * 3e-6
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTieredCost_AtThreshold(t *testing.T) {
	// exactly at threshold → all base
	got := tieredCost(Tier200k, ptr(3e-6), ptr(6e-6))
	want := float64(Tier200k) * 3e-6
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTieredCost_AboveThreshold(t *testing.T) {
	// 200_001 → 200_000 base + 1 at tiered rate
	got := tieredCost(Tier200k+1, ptr(3e-6), ptr(6e-6))
	want := float64(Tier200k)*3e-6 + 6e-6
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTieredCost_ZeroOrNegative(t *testing.T) {
	if tieredCost(0, ptr(3e-6), ptr(6e-6)) != 0 {
		t.Fatal("zero tokens should be 0 cost")
	}
	if tieredCost(-10, ptr(3e-6), ptr(6e-6)) != 0 {
		t.Fatal("negative tokens should be 0 cost")
	}
}

func TestTieredCost_MissingBase(t *testing.T) {
	if tieredCost(100, nil, ptr(6e-6)) != 0 {
		t.Fatal("missing base rate → 0 cost below threshold")
	}
}

func TestMatchModel_Exact(t *testing.T) {
	table := map[string]ModelPricing{"claude-opus-4-20250514": {}}
	if matchModel(table, "claude-opus-4-20250514") == nil {
		t.Fatal("exact lookup failed")
	}
}

func TestMatchModel_Prefix(t *testing.T) {
	table := map[string]ModelPricing{"anthropic/opus-4": {}}
	if matchModel(table, "opus-4") == nil {
		t.Fatal("anthropic/ prefix match failed")
	}
}

func TestMatchModel_Substring(t *testing.T) {
	table := map[string]ModelPricing{"vendor/claude-opus-4-20250514-beta": {}}
	if matchModel(table, "claude-opus-4-20250514") == nil {
		t.Fatal("substring match failed")
	}
}

func TestLive_Calculate_FullBreakdown(t *testing.T) {
	l := &Live{
		table: map[string]ModelPricing{
			"claude-test": {
				InputCostPerToken:           ptr(3e-6),
				OutputCostPerToken:          ptr(15e-6),
				CacheCreationInputTokenCost: ptr(3.75e-6),
				CacheReadInputTokenCost:    ptr(0.3e-6),
			},
		},
	}
	l.once.Do(func() {}) // mark loaded
	got := l.Calculate("claude-test", types.RawUsage{
		InputTokens:              1000,
		OutputTokens:             500,
		CacheCreationInputTokens: 2000,
		CacheReadInputTokens:     10000,
	})
	want := 1000*3e-6 + 500*15e-6 + 2000*3.75e-6 + 10000*0.3e-6
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestLive_Calculate_FastSpeedMultiplier(t *testing.T) {
	l := &Live{
		table: map[string]ModelPricing{
			"m": {
				InputCostPerToken:  ptr(1e-6),
				OutputCostPerToken: ptr(2e-6),
				ProviderSpecific: &struct {
					Fast *float64 `json:"fast,omitempty"`
				}{Fast: ptr(1.5)},
			},
		},
	}
	l.once.Do(func() {})
	got := l.Calculate("m", types.RawUsage{InputTokens: 100, OutputTokens: 200, Speed: "fast"})
	want := (100*1e-6 + 200*2e-6) * 1.5
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v want %v", got, want)
	}
}
