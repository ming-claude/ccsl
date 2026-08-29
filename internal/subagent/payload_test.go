package subagent

import (
	"strings"
	"testing"
)

// fullPayload is one invocation as Claude Code writes it: the fields the host
// always sends, plus the ones it omits per task rather than nulling.
const fullPayload = `{
  "session_id": "3f2b1c00-0000-4000-8000-000000000001",
  "transcript_path": "/Users/dev/.claude/projects/-Users-dev-src/3f2b1c00.jsonl",
  "cwd": "/Users/dev/src",
  "prompt_id": "p-17",
  "columns": 96,
  "tasks": [
    {
      "id": "agent_01",
      "name": "reviewer",
      "type": "local_agent",
      "status": "running",
      "description": "review the render budget",
      "label": "reading internal/render/align.go",
      "startTime": 1756425600000,
      "model": "claude-sonnet-4-5-20250929",
      "effort": "high",
      "contextWindowSize": 200000,
      "tokenCount": 68000,
      "tokenSamples": [60000, 62000, 64000, 68000],
      "cwd": "/Users/dev/src"
    },
    {
      "id": "agent_02",
      "type": "local_agent",
      "status": "pending",
      "description": "draft the migration",
      "label": "draft the migration",
      "startTime": 1756425610000,
      "effort": 32000,
      "tokenCount": 0,
      "tokenSamples": [],
      "cwd": "/Users/dev/src"
    }
  ]
}`

func TestParse(t *testing.T) {
	in, raw, err := Parse(strings.NewReader(fullPayload))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(raw) != len(fullPayload) {
		t.Errorf("raw payload = %d bytes, want %d", len(raw), len(fullPayload))
	}
	if in.Columns != 96 {
		t.Errorf("Columns = %d, want 96", in.Columns)
	}
	if in.SessionID == "" || in.TranscriptPath == "" || in.CWD == "" {
		t.Errorf("always-present fields missing: %+v", in)
	}
	if len(in.Tasks) != 2 {
		t.Fatalf("Tasks = %d, want 2", len(in.Tasks))
	}

	first := in.Tasks[0]
	if first.ID != "agent_01" || first.Name != "reviewer" || first.Status != "running" {
		t.Errorf("first task identity = %+v", first)
	}
	if first.StartTime != 1756425600000 {
		t.Errorf("StartTime = %d, want epoch milliseconds", first.StartTime)
	}
	if first.ContextWindowSize != 200000 || first.TokenCount != 68000 {
		t.Errorf("context fields = %d/%d", first.TokenCount, first.ContextWindowSize)
	}
	if got := first.Effort.String(); got != "high" {
		t.Errorf("named effort = %q, want %q", got, "high")
	}
	if len(first.TokenSamples) != 4 {
		t.Errorf("TokenSamples = %v, want 4 readings", first.TokenSamples)
	}

	// The second task is the shape the host sends before a model resolves:
	// no model, therefore no context window, and a numeric effort budget.
	second := in.Tasks[1]
	if second.Name != "" || second.Model != "" || second.ContextWindowSize != 0 {
		t.Errorf("absent fields decoded as present: %+v", second)
	}
	if got := second.Effort.String(); got != "32k" {
		t.Errorf("numeric effort = %q, want %q", got, "32k")
	}
	if second.TokenSamples == nil || len(second.TokenSamples) != 0 {
		t.Errorf("TokenSamples = %v, want an empty slice", second.TokenSamples)
	}
}

func TestParseEffortShapes(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{"level", `"xhigh"`, "xhigh"},
		{"budget", `48000`, "48k"},
		{"absent", ``, ""},
		{"null", `null`, ""},
		{"unexpected shape", `{"level":"high"}`, ""},
		{"zero budget", `0`, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			field := ""
			if tc.json != "" {
				field = `"effort": ` + tc.json + `,`
			}
			payload := `{"columns":80,"tasks":[{"id":"a",` + field +
				`"status":"running","label":"work","startTime":1}]}`

			in, _, err := Parse(strings.NewReader(payload))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got := in.Tasks[0].Effort.String(); got != tc.want {
				t.Errorf("Effort.String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseStripsControlCharacters(t *testing.T) {
	payload := `{"columns":80,"tasks":[{"id":"a\u001b[31m","name":"rev\u001b[0miewer",` +
		`"status":"running","label":"line one\nline two","description":"d\u0007esc",` +
		`"model":"claude-\u001bopus-4-5","effort":"hi\u0007gh","startTime":1}]}`

	in, _, err := Parse(strings.NewReader(payload))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	task := in.Tasks[0]
	for field, value := range map[string]string{
		"Name":        task.Name,
		"Label":       task.Label,
		"Description": task.Description,
		"Model":       task.Model,
		"Effort":      task.Effort.String(),
	} {
		if strings.ContainsAny(value, "\x1b\n\r\a") {
			t.Errorf("%s kept a control character: %q", field, value)
		}
	}
	// The id is matched against the host's own map and never displayed, so it
	// has to survive byte for byte.
	if task.ID != "a\x1b[31m" {
		t.Errorf("ID = %q, want it passed through unchanged", task.ID)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"not json", "hello"},
		{"truncated", `{"columns":80,"tasks":[`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Parse(strings.NewReader(tc.input)); err == nil {
				t.Error("want an error, got nil")
			}
		})
	}
}
