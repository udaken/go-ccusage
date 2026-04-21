package pricing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/udaken/go-ccusage/internal/types"
)

// LiteLLMURL is the upstream pricing catalogue.
const LiteLLMURL = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"

// Tier200k is the token threshold above which Claude 1M-context pricing applies.
const Tier200k = 200_000

// ModelPricing carries the rates used to compute cost for one entry.
type ModelPricing struct {
	InputCostPerToken                 *float64 `json:"input_cost_per_token,omitempty"`
	OutputCostPerToken                *float64 `json:"output_cost_per_token,omitempty"`
	CacheCreationInputTokenCost       *float64 `json:"cache_creation_input_token_cost,omitempty"`
	CacheReadInputTokenCost           *float64 `json:"cache_read_input_token_cost,omitempty"`
	InputCostAbove200k                *float64 `json:"input_cost_per_token_above_200k_tokens,omitempty"`
	OutputCostAbove200k               *float64 `json:"output_cost_per_token_above_200k_tokens,omitempty"`
	CacheCreationCostAbove200k        *float64 `json:"cache_creation_input_token_cost_above_200k_tokens,omitempty"`
	CacheReadCostAbove200k            *float64 `json:"cache_read_input_token_cost_above_200k_tokens,omitempty"`
	ProviderSpecific                  *struct {
		Fast *float64 `json:"fast,omitempty"`
	} `json:"provider_specific_entry,omitempty"`
}

// Fetcher exposes cost calculation — kept as an interface so the loader can be
// configured with an offline / noop implementation.
type Fetcher interface {
	Calculate(model string, u types.RawUsage) float64
}

// Noop returns 0 regardless of input — used when Mode == display or pricing
// data can't be loaded.
type Noop struct{}

func NewNoop() *Noop { return &Noop{} }

func (Noop) Calculate(string, types.RawUsage) float64 { return 0 }

// Live fetches pricing from LiteLLM on demand (with disk cache fallback) and
// implements Fetcher.
type Live struct {
	once   sync.Once
	err    error
	table  map[string]ModelPricing
	offline bool
}

// New creates a pricing fetcher. Offline uses only the on-disk cache.
func New(offline bool) *Live {
	return &Live{offline: offline}
}

func (l *Live) load() {
	l.once.Do(func() {
		if l.offline {
			l.table, l.err = loadCache()
			return
		}
		l.table, l.err = fetchLive()
		if l.err != nil {
			if t, err2 := loadCache(); err2 == nil {
				l.table = t
				l.err = nil
			}
		} else {
			_ = saveCache(l.table)
		}
	})
}

// Calculate resolves the model and returns per-entry cost.
func (l *Live) Calculate(model string, u types.RawUsage) float64 {
	l.load()
	if l.err != nil || l.table == nil {
		return 0
	}
	p := matchModel(l.table, model)
	if p == nil {
		return 0
	}
	cost := 0.0
	cost += tieredCost(u.InputTokens, p.InputCostPerToken, p.InputCostAbove200k)
	cost += tieredCost(u.OutputTokens, p.OutputCostPerToken, p.OutputCostAbove200k)
	cost += tieredCost(u.CacheCreationInputTokens, p.CacheCreationInputTokenCost, p.CacheCreationCostAbove200k)
	cost += tieredCost(u.CacheReadInputTokens, p.CacheReadInputTokenCost, p.CacheReadCostAbove200k)

	if u.Speed == "fast" && p.ProviderSpecific != nil && p.ProviderSpecific.Fast != nil {
		cost *= *p.ProviderSpecific.Fast
	}
	return cost
}

// tieredCost computes cost honoring the 200k split.
func tieredCost(total int, base, above *float64) float64 {
	if total <= 0 {
		return 0
	}
	if total > Tier200k && above != nil {
		below := Tier200k
		aboveCnt := total - Tier200k
		c := float64(aboveCnt) * (*above)
		if base != nil {
			c += float64(below) * (*base)
		}
		return c
	}
	if base != nil {
		return float64(total) * (*base)
	}
	return 0
}

// matchModel implements ccusage's prefix + substring lookup.
func matchModel(table map[string]ModelPricing, model string) *ModelPricing {
	if p, ok := table[model]; ok {
		return &p
	}
	for _, pre := range []string{"anthropic/", "claude-3-5-", "claude-3-", "claude-", "openrouter/openai/"} {
		if p, ok := table[pre+model]; ok {
			return &p
		}
	}
	low := strings.ToLower(model)
	for k, v := range table {
		kl := strings.ToLower(k)
		if strings.Contains(kl, low) || strings.Contains(low, kl) {
			p := v
			return &p
		}
	}
	return nil
}

func fetchLive() (map[string]ModelPricing, error) {
	ctx, cancel := newTimeoutCtx(15 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", LiteLLMURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("pricing fetch: http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var table map[string]ModelPricing
	if err := json.Unmarshal(body, &table); err != nil {
		return nil, err
	}
	return table, nil
}

func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "go-ccusage", "pricing.json"), nil
}

func loadCache() (map[string]ModelPricing, error) {
	p, err := cachePath()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var table map[string]ModelPricing
	if err := json.NewDecoder(f).Decode(&table); err != nil {
		return nil, err
	}
	if len(table) == 0 {
		return nil, errors.New("empty pricing cache")
	}
	return table, nil
}

func saveCache(table map[string]ModelPricing) error {
	p, err := cachePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	if err := enc.Encode(table); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
