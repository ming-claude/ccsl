package input

type StdinData struct {
	CWD            string         `json:"cwd"`
	SessionID      string         `json:"session_id"`
	SessionName    string         `json:"session_name"`
	TranscriptPath string         `json:"transcript_path"`
	Version        string         `json:"version"`
	Model          *Model         `json:"model"`
	Workspace      *Workspace     `json:"workspace"`
	Cost           *Cost          `json:"cost"`
	ContextWindow  *ContextWindow `json:"context_window"`
	RateLimits     *RateLimits    `json:"rate_limits"`
	Vim            *VimInfo       `json:"vim"`
	Agent          *AgentInfo     `json:"agent"`
	Worktree       *WorktreeInfo  `json:"worktree"`
	OutputStyle    *OutputStyle   `json:"output_style"`
	Effort         *EffortInfo    `json:"effort"`
	FastMode       bool           `json:"fast_mode"`
	PromptCache    *PromptCache   `json:"prompt_cache"`
	ExceedsTokens  bool           `json:"exceeds_200k_tokens"`
}

type Model struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type Workspace struct {
	CurrentDir string   `json:"current_dir"`
	ProjectDir string   `json:"project_dir"`
	AddedDirs  []string `json:"added_dirs"`
}

type Cost struct {
	TotalCostUSD       float64 `json:"total_cost_usd"`
	TotalDurationMs    int64   `json:"total_duration_ms"`
	TotalAPIDurationMs int64   `json:"total_api_duration_ms"`
	TotalLinesAdded    int     `json:"total_lines_added"`
	TotalLinesRemoved  int     `json:"total_lines_removed"`
}

type ContextWindow struct {
	TotalInputTokens    int           `json:"total_input_tokens"`
	TotalOutputTokens   int           `json:"total_output_tokens"`
	ContextWindowSize   int           `json:"context_window_size"`
	UsedPercentage      int           `json:"used_percentage"`
	RemainingPercentage int           `json:"remaining_percentage"`
	CurrentUsage        *CurrentUsage `json:"current_usage"`
}

type CurrentUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

type RateLimits struct {
	FiveHour *RateLimit `json:"five_hour"`
	SevenDay *RateLimit `json:"seven_day"`
}

type RateLimit struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

type VimInfo struct {
	Mode string `json:"mode"`
}

type AgentInfo struct {
	Name string `json:"name"`
}

type WorktreeInfo struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Branch         string `json:"branch"`
	OriginalCWD    string `json:"original_cwd"`
	OriginalBranch string `json:"original_branch"`
}

type OutputStyle struct {
	Name string `json:"name"`
}

// EffortInfo carries the current reasoning effort level. Absent when the model
// does not support the effort parameter. Level is one of low/medium/high/xhigh/max.
type EffortInfo struct {
	Level string `json:"level"`
}

// PromptCache is the main conversation's prompt-cache health. Absent until the
// first API response. ExpiresAt, HitRatio and RecacheTokensIfCold are null in
// some states (no cache tokens on the last response, right after compaction).
type PromptCache struct {
	Warm                bool     `json:"warm"`             // cached prefix still inside its TTL
	CachingObserved     bool     `json:"caching_observed"` // false: caching off / not reported
	TTL                 string   `json:"ttl"`              // "5m" | "1h"
	ExpiresAt           *int64   `json:"expires_at"`       // unix seconds when the prefix goes cold
	Requests            int      `json:"requests"`
	Misses              int      `json:"misses"`
	HitRatio            *float64 `json:"hit_ratio"`              // 0-1
	RecacheTokensIfCold *int     `json:"recache_tokens_if_cold"` // tokens the next request re-caches if cold
}
