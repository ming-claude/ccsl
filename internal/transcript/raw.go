package transcript

import (
	gojson "github.com/goccy/go-json"
)

// The decode structs below name only the fields the status line uses. Every
// other key — including the tool_result bodies and Write/Edit payloads that
// make single lines hundreds of kilobytes long — is walked by the decoder and
// never materialised, which is what keeps a multi-megabyte transcript cheap.

// entry is one JSONL line. Two families share the file: conversation entries
// (user, assistant, system, attachment) carry uuid/parentUuid/timestamp, while
// latch records (mode, permission-mode, cost-state, ai-title, ...) carry none
// of the three, so nothing here may be treated as always present.
type entry struct {
	Type      string  `json:"type"`
	Subtype   string  `json:"subtype"`
	Timestamp string  `json:"timestamp"`
	SessionID string  `json:"sessionId"`
	Message   message `json:"message"`

	// PermissionMode is carried both by user entries and by the
	// permission-mode latch record, under the same key.
	PermissionMode string `json:"permissionMode"`
}

type message struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Content blocks `json:"content"`
	Usage   *usage `json:"usage"`
}

// blocks is message.content, which is an array of content blocks on assistant
// entries and on most user entries, but a plain string on a user entry the
// person typed themselves.
type blocks []block

func (bs *blocks) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || data[0] != '[' {
		return nil
	}
	type raw []block
	var r raw
	if err := gojson.Unmarshal(data, &r); err != nil {
		return err
	}
	*bs = blocks(r)
	return nil
}

// block is a content block. Unknown types — assistant entries carry a
// `fallback` block when a model reroutes, tool results carry `tool_reference`
// — decode into a block whose Type nothing matches, and are ignored.
type block struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Text      string    `json:"text"`
	ToolUseID string    `json:"tool_use_id"`
	Input     toolInput `json:"input"`
}

// toolInput is the subset of tool arguments worth showing in a status line.
// The arguments left out are the expensive ones: a Write body, an Edit's two
// versions of a hunk, a Workflow script.
type toolInput struct {
	Command     string `json:"command"`     // Bash, Monitor
	FilePath    string `json:"file_path"`   // Read, Write, Edit
	Pattern     string `json:"pattern"`     // Grep, Glob
	Skill       string `json:"skill"`       // Skill
	Subject     string `json:"subject"`     // TaskCreate
	Description string `json:"description"` // Workflow
	URL         string `json:"url"`         // WebFetch
	Query       string `json:"query"`       // WebSearch, ToolSearch
}

type usage struct {
	InputTokens              int              `json:"input_tokens"`
	OutputTokens             int              `json:"output_tokens"`
	CacheCreationInputTokens int              `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int              `json:"cache_read_input_tokens"`
	OutputTokensDetails      *outputDetails   `json:"output_tokens_details"`
	CacheCreation            *cacheCreation   `json:"cache_creation"`
	Iterations               []usageIteration `json:"iterations"`
}

type outputDetails struct {
	ThinkingTokens int `json:"thinking_tokens"`
}

type cacheCreation struct {
	Ephemeral1h int `json:"ephemeral_1h_input_tokens"`
	Ephemeral5m int `json:"ephemeral_5m_input_tokens"`
}

// usageIteration is one API call inside a turn. There is more than one only
// when the turn fell back to another model, and the enclosing usage object
// then mirrors the last iteration alone.
type usageIteration struct {
	Model                    string `json:"model"`
	InputTokens              int    `json:"input_tokens"`
	OutputTokens             int    `json:"output_tokens"`
	CacheCreationInputTokens int    `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int    `json:"cache_read_input_tokens"`
}

// compactEntry is a system/compact_boundary line. The JSONL form is camelCase
// throughout; only the SDK's stream-json schema uses compact_metadata.
type compactEntry struct {
	CompactMetadata struct {
		Trigger                 string `json:"trigger"` // manual | auto
		PreTokens               int    `json:"preTokens"`
		PostTokens              int    `json:"postTokens"`
		CumulativeDroppedTokens int    `json:"cumulativeDroppedTokens"`
	} `json:"compactMetadata"`
}

// costEntry is the cost-state latch record.
type costEntry struct {
	TotalCostUSD      float64                   `json:"totalCostUSD"`
	TotalAPIDuration  int64                     `json:"totalAPIDuration"`
	TotalToolDuration int64                     `json:"totalToolDuration"`
	TotalDuration     int64                     `json:"totalDuration"`
	TotalLinesAdded   int                       `json:"totalLinesAdded"`
	TotalLinesRemoved int                       `json:"totalLinesRemoved"`
	StartTime         int64                     `json:"startTime"` // epoch milliseconds
	ModelUsage        map[string]costModelUsage `json:"modelUsage"`
}

// costModelUsage is a ModelUsage field for field, under the ledger's names.
type costModelUsage struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	WebSearchRequests        int     `json:"webSearchRequests"`
	CostUSD                  float64 `json:"costUSD"`
}
