package input

// StdinData is the JSON payload Claude Code writes to our stdin.
//
// Presence rules below were read off Claude Code 2.1.250's payload builder.
// The builder emits optional members through conditional spreads, so a field
// is either absent or valid — it is never JSON null. The one exception is
// context_window, which is always present and whose three usage members are
// explicitly null until the first API response of a session (and again after
// /compact). Those three are pointers so "no data yet" stays distinct from 0;
// everything else that is merely optional uses a pointer or an empty string.
type StdinData struct {
	CWD            string `json:"cwd"`
	SessionID      string `json:"session_id"`
	SessionName    string `json:"session_name"`
	PromptID       string `json:"prompt_id"`
	TranscriptPath string `json:"transcript_path"`
	Version        string `json:"version"`

	// AgentType is undocumented but emitted whenever Claude Code runs under
	// --agent; it carries the same value as Agent.Name.
	AgentType string `json:"agent_type"`

	Model         *Model         `json:"model"`
	Workspace     *Workspace     `json:"workspace"`
	Cost          *Cost          `json:"cost"`
	ContextWindow *ContextWindow `json:"context_window"`
	RateLimits    *RateLimits    `json:"rate_limits"`
	Vim           *VimInfo       `json:"vim"`
	Agent         *AgentInfo     `json:"agent"`
	Worktree      *WorktreeInfo  `json:"worktree"`
	OutputStyle   *OutputStyle   `json:"output_style"`
	Effort        *EffortInfo    `json:"effort"`
	PR            *PRInfo        `json:"pr"`
	Remote        *RemoteInfo    `json:"remote"`
	PromptCache   *PromptCache   `json:"prompt_cache"`

	// FastMode and Thinking are pointers so that a Claude Code build that
	// predates them stays distinguishable from one that reports them off.
	FastMode *bool         `json:"fast_mode"`
	Thinking *ThinkingInfo `json:"thinking"`

	ExceedsTokens bool `json:"exceeds_200k_tokens"`
}

type Model struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type Workspace struct {
	CurrentDir string   `json:"current_dir"`
	ProjectDir string   `json:"project_dir"`
	AddedDirs  []string `json:"added_dirs"`

	// GitWorktree is the name git registered for a linked worktree. Unlike
	// Worktree below it is populated for any linked worktree, not only for
	// Claude Code's own worktree sessions.
	GitWorktree string `json:"git_worktree"`

	// Repo is parsed by Claude Code from the origin remote, saving us a
	// subprocess. Absent outside a git repo or when origin is unparseable.
	Repo *Repo `json:"repo"`
}

// Repo identifies the origin remote. Host keeps its port for http(s) remotes
// and drops it for ssh ones, matching Claude Code's parser.
type Repo struct {
	Host  string `json:"host"`
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

type Cost struct {
	TotalCostUSD       float64 `json:"total_cost_usd"`
	TotalDurationMs    int64   `json:"total_duration_ms"`
	TotalAPIDurationMs int64   `json:"total_api_duration_ms"`
	TotalLinesAdded    int     `json:"total_lines_added"`
	TotalLinesRemoved  int     `json:"total_lines_removed"`
}

type ContextWindow struct {
	TotalInputTokens  int `json:"total_input_tokens"`
	TotalOutputTokens int `json:"total_output_tokens"`
	ContextWindowSize int `json:"context_window_size"`

	// CurrentUsage, UsedPercentage and RemainingPercentage are null until the
	// first API response, and null again after /compact until the next one.
	CurrentUsage        *CurrentUsage `json:"current_usage"`
	UsedPercentage      *int          `json:"used_percentage"`
	RemainingPercentage *int          `json:"remaining_percentage"`
}

// InputTokens returns the token count Claude Code's own percentage is based
// on: input plus both cache figures, deliberately excluding output.
func (c *ContextWindow) InputTokens() (int, bool) {
	if c == nil || c.CurrentUsage == nil {
		return 0, false
	}
	u := c.CurrentUsage
	return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens, true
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

// ThinkingInfo reports whether extended thinking is on for the session.
type ThinkingInfo struct {
	Enabled bool `json:"enabled"`
}

// Review states Claude Code produces for PRInfo.ReviewState. A draft masks the
// review decision, so "draft" and "approved" are mutually exclusive.
const (
	ReviewDraft            = "draft"
	ReviewApproved         = "approved"
	ReviewChangesRequested = "changes_requested"
	ReviewPending          = "pending"
)

// PRInfo describes the open pull request for the current branch, or the open
// merge request when the remote is GitLab. Absent on the default branch, once
// the PR merges or closes, and whenever gh/glab cannot answer.
type PRInfo struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	ReviewState string `json:"review_state"`
	// Kind is "mr" for a GitLab merge request and empty for a GitHub PR.
	Kind string `json:"kind"`
}

// IsMergeRequest reports whether this describes a GitLab merge request.
func (p *PRInfo) IsMergeRequest() bool { return p != nil && p.Kind == "mr" }

// RemoteInfo is undocumented. It is present exactly when this Claude Code
// process is driven over a remote transport (Remote Control, ssh, direct),
// which also guarantees Workspace.Repo, Workspace.GitWorktree and PR are absent.
// SessionID duplicates the top-level session id, so presence is the signal.
type RemoteInfo struct {
	SessionID string `json:"session_id"`
}

// FastModeOn reports whether fast mode is on, and whether the field was present.
func (s *StdinData) FastModeOn() (on, known bool) {
	if s == nil || s.FastMode == nil {
		return false, false
	}
	return *s.FastMode, true
}

// ThinkingOn reports whether extended thinking is on, and whether it was reported.
func (s *StdinData) ThinkingOn() (on, known bool) {
	if s == nil || s.Thinking == nil {
		return false, false
	}
	return s.Thinking.Enabled, true
}

// Dir returns the directory the session is working in, preferring the
// top-level cwd and falling back to the workspace copy. The two always agree
// when both are set; the fallback matters only for partial payloads.
func (s *StdinData) Dir() string {
	if s == nil {
		return ""
	}
	if s.CWD != "" {
		return s.CWD
	}
	if s.Workspace != nil {
		return s.Workspace.CurrentDir
	}
	return ""
}
