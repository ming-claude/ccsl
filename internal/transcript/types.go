package transcript

import "time"

// TranscriptData is everything ccsl derives from one session transcript.
//
// Timestamps in the file are not monotonic — attachments carry their own
// creation time, and system entries such as api_error and
// model_refusal_fallback are appended retroactively with the time of the event
// they describe — so file order and time order are two different orders, and
// each field below says which one produced it.
type TranscriptData struct {
	SessionID string `json:"session_id"`

	// ServedModel is the model that actually answered the most recent turn.
	// It is the only way to see a silent reroute (a refusal fallback, or a
	// capacity reroute): the status line payload keeps reporting the model
	// the user selected.
	ServedModel string `json:"served_model,omitempty"`

	// PermissionMode is the session's current permission mode
	// ("auto", "bypassPermissions", ...). The payload omits it deliberately,
	// so the transcript is the only source.
	PermissionMode string `json:"permission_mode,omitempty"`

	// LastResponseTime is the newest time any real API response carries.
	// LastUserTime is the time on the last user entry in the file, which is
	// when the most recent request was made, and so the anchor a cache
	// countdown runs from.
	LastResponseTime time.Time `json:"last_response_time"`
	LastUserTime     time.Time `json:"last_user_time"`

	// CacheTTL is the prompt-cache lifetime the last turn wrote: "1h", "5m",
	// or empty when the turn created no cache.
	CacheTTL string `json:"cache_ttl,omitempty"`

	ActiveTools    []ToolInfo     `json:"active_tools"`    // issued, no result yet; newest first
	CompletedTools int            `json:"completed_tools"` // tool_use blocks that got a tool_result
	ToolStats      map[string]int `json:"tool_stats"`      // tool name → invocations
	Skills         []string       `json:"skills"`          // Skill invocations, in order

	// UsageStats totals the session, counting each API response once.
	UsageStats UsageStats `json:"usage_stats"`
	// LastTurn is the usage of the most recent answerable assistant entry —
	// the same entry Claude Code measures the context window against.
	LastTurn TurnUsage `json:"last_turn"`

	Compactions CompactionStats `json:"compactions"`

	// Cost is the session's own cost ledger, present only when Claude Code has
	// latched one into the transcript. It is authoritative and needs no
	// summing; when absent, the payload's cost object is the fallback.
	Cost *CostState `json:"cost,omitempty"`

	// Tasks is the session's task list, read from <claude dir>/tasks/<session id>
	// rather than replayed from TaskCreate/TaskUpdate tool calls.
	Tasks     []Task `json:"tasks"`
	TasksDone int    `json:"tasks_done"`

	// SkippedLines counts lines that were unparseable or too long to buffer.
	// Every other field still describes the lines that did parse.
	SkippedLines int `json:"skipped_lines,omitempty"`
}

// UsageStats holds token totals for the whole session.
type UsageStats struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	ThinkingTokens           int `json:"thinking_tokens"` // subset of OutputTokens
	Responses                int `json:"responses"`       // distinct API responses counted
}

// Total is every token the session paid for, cached reads included.
func (u UsageStats) Total() int {
	return u.InputTokens + u.OutputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
}

// TurnUsage is the usage of a single API response.
type TurnUsage struct {
	Model                    string    `json:"model,omitempty"`
	Time                     time.Time `json:"time"`
	InputTokens              int       `json:"input_tokens"`
	OutputTokens             int       `json:"output_tokens"`
	CacheCreationInputTokens int       `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int       `json:"cache_read_input_tokens"`
	ThinkingTokens           int       `json:"thinking_tokens"`
}

// ContextTokens is the conversation size the turn was charged for, which is
// how Claude Code sizes the context window.
func (t TurnUsage) ContextTokens() int {
	return t.InputTokens + t.CacheCreationInputTokens + t.CacheReadInputTokens + t.OutputTokens
}

// ToolInfo describes one tool invocation.
type ToolInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Context string `json:"context,omitempty"` // file path, command snippet, pattern
}

// CompactionStats counts the compaction boundaries in the session.
type CompactionStats struct {
	Total  int `json:"total"`
	Manual int `json:"manual"`
	Auto   int `json:"auto"`
	// ReclaimedTokens is the largest cumulative drop reported by any
	// boundary — the counter is cumulative, so boundaries must not be summed.
	ReclaimedTokens int       `json:"reclaimed_tokens"`
	Last            time.Time `json:"last"`
}

// CostState is the cost ledger Claude Code latches into the transcript.
type CostState struct {
	TotalCostUSD      float64               `json:"total_cost_usd"`
	TotalAPIDuration  time.Duration         `json:"total_api_duration"`
	TotalToolDuration time.Duration         `json:"total_tool_duration"`
	TotalDuration     time.Duration         `json:"total_duration"`
	LinesAdded        int                   `json:"lines_added"`
	LinesRemoved      int                   `json:"lines_removed"`
	StartTime         time.Time             `json:"start_time"`
	ModelUsage        map[string]ModelUsage `json:"model_usage,omitempty"`
}

// ModelUsage is one model's share of the session cost ledger.
type ModelUsage struct {
	InputTokens              int     `json:"input_tokens"`
	OutputTokens             int     `json:"output_tokens"`
	CacheReadInputTokens     int     `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int     `json:"cache_creation_input_tokens"`
	WebSearchRequests        int     `json:"web_search_requests"`
	CostUSD                  float64 `json:"cost_usd"`
}

// Task is one entry of the session's task list.
type Task struct {
	ID         string `json:"id"`
	Subject    string `json:"subject"`
	ActiveForm string `json:"active_form,omitempty"` // "Backing up the database"
	Status     string `json:"status"`                // pending | in_progress | completed
}

// ActiveTask returns the task currently in progress, or nil.
func (d *TranscriptData) ActiveTask() *Task {
	for i := range d.Tasks {
		if d.Tasks[i].Status == "in_progress" {
			return &d.Tasks[i]
		}
	}
	return nil
}
