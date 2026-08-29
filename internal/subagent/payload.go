// Package subagent renders the rows Claude Code's agent panel shows while
// subagents are running.
//
// Claude Code writes one JSON object naming every live task to our stdin and
// reads NDJSON back, one {"id","content"} object per row we want to replace.
// The host contract is harsher here than on the status line: a non-zero exit,
// a run past the 5 s timeout or an unparseable line costs not just the
// offending row but the entire decoration map, so every row in the panel
// reverts to its default. Nothing in this package returns an error the caller
// cannot ignore, and every field is treated as optional even when the payload
// promises it.
package subagent

import (
	"errors"
	"fmt"
	"io"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/input"
)

// maxPayload caps the read. Sixteen token samples per task and a one-line
// label put a realistic payload in the low kilobytes; the cap only bounds a
// pathological one.
const maxPayload = 1 << 20

// Input is the JSON object Claude Code writes to our stdin.
//
// The hook input builder is called without a permission mode or an options
// bag, so `permission_mode`, `agent_id`, `effort` and `hook_event_name` are
// structurally absent from this event however the hooks documentation reads.
// Optional members are omitted rather than sent as null.
type Input struct {
	SessionID string `json:"session_id"`
	// TranscriptPath is the main session's JSONL, not the task's: there is no
	// per-subagent transcript in this payload.
	TranscriptPath string `json:"transcript_path"`
	CWD            string `json:"cwd"`
	PromptID       string `json:"prompt_id"`
	AgentType      string `json:"agent_type"`
	// Columns is the width the panel gives a row. It is authoritative —
	// COLUMNS is not set for this invocation — and may legitimately be 0.
	Columns int `json:"columns"`
	// Tasks always holds at least one task: the host does not invoke the
	// command when no subagent is live.
	Tasks []Task `json:"tasks"`
}

// Task is one subagent row's state.
type Task struct {
	// ID is the agent id and the key the host matches our output against, so
	// it is passed back byte for byte and never rendered.
	ID string `json:"id"`
	// Name is the registered agent name, the one SendMessage addresses. It is
	// absent for an unnamed agent.
	Name string `json:"name"`
	// Type is always "local_agent": the other task kinds never reach this
	// hook.
	Type   string `json:"type"`
	Status string `json:"status"`
	// Description is the Task tool's description argument, fixed at spawn.
	Description string `json:"description"`
	// Label is the live one-line progress summary, falling back to
	// Description before the first summary exists.
	Label string `json:"label"`
	// StartTime is epoch milliseconds. The payload carries no end time, so a
	// finished agent's age keeps growing.
	StartTime int64 `json:"startTime"`
	// Model is absent until the agent's model resolves, and
	// ContextWindowSize is absent exactly then.
	Model             string  `json:"model"`
	Effort            *Effort `json:"effort"`
	ContextWindowSize int     `json:"contextWindowSize"`
	// TokenCount approximates current context occupancy: the newest assistant
	// message's input plus cache tokens, plus the output tokens so far.
	TokenCount int `json:"tokenCount"`
	// TokenSamples is the last 16 TokenCount readings, oldest first, one per
	// host tick. It is history we cannot rebuild ourselves — each invocation
	// is a fresh process — and it resets when the terminal is resized.
	TokenSamples []int  `json:"tokenSamples"`
	CWD          string `json:"cwd"`
}

// Effort is either a named reasoning level — low, medium, high, xhigh, max —
// or an integer token budget. It is absent when the agent inherits the
// session's effort.
type Effort struct {
	Level  string
	Budget int
}

// UnmarshalJSON accepts both shapes and swallows anything else: effort is
// decoration, and rejecting the payload over it would cost every row in the
// panel its decoration.
func (e *Effort) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if data[0] == '"' {
		_ = gojson.Unmarshal(data, &e.Level)
		return nil
	}
	_ = gojson.Unmarshal(data, &e.Budget)
	return nil
}

// String renders the effort for display, empty when there is none.
func (e *Effort) String() string {
	switch {
	case e == nil:
		return ""
	case e.Level != "":
		return e.Level
	case e.Budget > 0:
		return formatTokens(e.Budget)
	}
	return ""
}

// Parse reads one payload and returns it with the raw bytes the debug record
// keeps.
//
// Every string that reaches the terminal is stripped of control characters
// here, so no renderer downstream has to remember: a label is an LLM-written
// summary of whatever the agent is reading, and an ESC in it would desync the
// width budget while a newline would split the row and break the protocol.
// The task id is left alone — it is matched against the host's own map and is
// never displayed.
func Parse(r io.Reader) (*Input, []byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxPayload))
	if err != nil {
		return nil, nil, fmt.Errorf("reading subagent payload: %w", err)
	}
	if len(raw) == 0 {
		return nil, nil, errors.New("empty subagent payload")
	}
	var in Input
	if err := gojson.Unmarshal(raw, &in); err != nil {
		return nil, raw, fmt.Errorf("parsing subagent payload: %w", err)
	}
	for i := range in.Tasks {
		t := &in.Tasks[i]
		t.Name = input.StripControl(t.Name)
		t.Status = input.StripControl(t.Status)
		t.Description = input.StripControl(t.Description)
		t.Label = input.StripControl(t.Label)
		t.Model = input.StripControl(t.Model)
		if t.Effort != nil {
			t.Effort.Level = input.StripControl(t.Effort.Level)
		}
	}
	return &in, raw, nil
}
