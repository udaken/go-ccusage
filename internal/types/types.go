package types

import "time"

// CostMode controls how per-entry cost is determined.
type CostMode string

const (
	CostModeAuto      CostMode = "auto"
	CostModeCalculate CostMode = "calculate"
	CostModeDisplay   CostMode = "display"
)

// SortOrder controls aggregate ordering.
type SortOrder string

const (
	SortAsc  SortOrder = "asc"
	SortDesc SortOrder = "desc"
)

// RawUsageEntry mirrors a single JSONL line from Claude Code.
type RawUsageEntry struct {
	CWD       string          `json:"cwd,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Timestamp string          `json:"timestamp"`
	Version   string          `json:"version,omitempty"`
	Message   RawMessage      `json:"message"`
	CostUSD   *float64        `json:"costUSD,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
	IsAPIError bool           `json:"isApiErrorMessage,omitempty"`
}

// RawMessage is the nested "message" object.
type RawMessage struct {
	Usage   RawUsage      `json:"usage"`
	Model   string        `json:"model,omitempty"`
	ID      string        `json:"id,omitempty"`
	Content []RawContent  `json:"content,omitempty"`
}

type RawContent struct {
	Text string `json:"text,omitempty"`
}

// RawUsage contains the token counts as reported by the Anthropic API.
type RawUsage struct {
	InputTokens              int    `json:"input_tokens"`
	OutputTokens             int    `json:"output_tokens"`
	CacheCreationInputTokens int    `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int    `json:"cache_read_input_tokens,omitempty"`
	Speed                    string `json:"speed,omitempty"`
}

// LoadedEntry is the normalised per-line record used throughout the app.
type LoadedEntry struct {
	Timestamp                time.Time
	Model                    string // with "-fast" suffix applied when speed == "fast"
	RawModel                 string // without suffix — used for pricing lookup
	Speed                    string // "", "standard", "fast"
	InputTokens              int
	OutputTokens             int
	CacheCreationInputTokens int
	CacheReadInputTokens     int
	CostUSD                  float64
	Project                  string
	SessionID                string
	Version                  string
}

// TokenCounts is a plain bag of the four token buckets.
type TokenCounts struct {
	InputTokens              int `json:"inputTokens"`
	OutputTokens             int `json:"outputTokens"`
	CacheCreationInputTokens int `json:"cacheCreationInputTokens"`
	CacheReadInputTokens     int `json:"cacheReadInputTokens"`
}

// TotalTokens returns the sum of all four buckets.
func (t TokenCounts) TotalTokens() int {
	return t.InputTokens + t.OutputTokens + t.CacheCreationInputTokens + t.CacheReadInputTokens
}

// ModelBreakdown reports per-model aggregated counts within a bucket.
type ModelBreakdown struct {
	ModelName            string  `json:"modelName"`
	InputTokens          int     `json:"inputTokens"`
	OutputTokens         int     `json:"outputTokens"`
	CacheCreationTokens  int     `json:"cacheCreationTokens"`
	CacheReadTokens      int     `json:"cacheReadTokens"`
	Cost                 float64 `json:"cost"`
}

// DailyUsage is one row of the daily report.
type DailyUsage struct {
	Date                string           `json:"date"`
	Project             string           `json:"project,omitempty"`
	InputTokens         int              `json:"inputTokens"`
	OutputTokens        int              `json:"outputTokens"`
	CacheCreationTokens int              `json:"cacheCreationTokens"`
	CacheReadTokens     int              `json:"cacheReadTokens"`
	TotalCost           float64          `json:"totalCost"`
	ModelsUsed          []string         `json:"modelsUsed"`
	ModelBreakdowns     []ModelBreakdown `json:"modelBreakdowns"`
}

// MonthlyUsage is one row of the monthly report.
type MonthlyUsage struct {
	Month               string           `json:"month"`
	Project             string           `json:"project,omitempty"`
	InputTokens         int              `json:"inputTokens"`
	OutputTokens        int              `json:"outputTokens"`
	CacheCreationTokens int              `json:"cacheCreationTokens"`
	CacheReadTokens     int              `json:"cacheReadTokens"`
	TotalCost           float64          `json:"totalCost"`
	ModelsUsed          []string         `json:"modelsUsed"`
	ModelBreakdowns     []ModelBreakdown `json:"modelBreakdowns"`
}

// SessionUsage is one row of the session report.
type SessionUsage struct {
	SessionID           string           `json:"sessionId"`
	ProjectPath         string           `json:"projectPath"`
	InputTokens         int              `json:"inputTokens"`
	OutputTokens        int              `json:"outputTokens"`
	CacheCreationTokens int              `json:"cacheCreationTokens"`
	CacheReadTokens     int              `json:"cacheReadTokens"`
	TotalCost           float64          `json:"totalCost"`
	LastActivity        string           `json:"lastActivity"`
	Versions            []string         `json:"versions"`
	ModelsUsed          []string         `json:"modelsUsed"`
	ModelBreakdowns     []ModelBreakdown `json:"modelBreakdowns"`
}

// BurnRate describes the consumption pace of an active session block.
type BurnRate struct {
	TokensPerMinute             float64 `json:"tokensPerMinute"`
	TokensPerMinuteForIndicator float64 `json:"tokensPerMinuteForIndicator"`
	CostPerHour                 float64 `json:"costPerHour"`
}

// Projection extrapolates an active block's usage to its 5h wall-clock end.
type Projection struct {
	TotalTokens      int     `json:"totalTokens"`
	TotalCost        float64 `json:"totalCost"`
	RemainingMinutes int     `json:"remainingMinutes"`
}

// SessionBlock is one 5h billing window (or a gap between windows).
type SessionBlock struct {
	ID                  string        `json:"id"`
	StartTime           time.Time     `json:"startTime"`
	EndTime             time.Time     `json:"endTime"`
	ActualEndTime       *time.Time    `json:"actualEndTime,omitempty"`
	IsActive            bool          `json:"isActive"`
	IsGap               bool          `json:"isGap"`
	Entries             []LoadedEntry `json:"-"`
	TokenCounts         TokenCounts   `json:"tokenCounts"`
	CostUSD             float64       `json:"costUSD"`
	Models              []string      `json:"models"`
	UsageLimitResetTime *time.Time    `json:"usageLimitResetTime,omitempty"`
	BurnRate            *BurnRate     `json:"burnRate,omitempty"`
	Projection          *Projection   `json:"projection,omitempty"`
}
