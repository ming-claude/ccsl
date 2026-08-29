package subagent

import (
	"bytes"
	"strings"
	"testing"
	"time"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/render"
)

// startMs is the spawn time the fixtures use; renderAt renders 185 s later.
const startMs = 1756425600000

func renderAt(seconds int) time.Time {
	return time.UnixMilli(startMs + int64(seconds)*1000)
}

func testConfig(style string) *config.Config {
	return &config.Config{
		Style: style,
		ThemeColors: map[string]config.SegmentColor{
			groupName:    {Fg: "#8be9fd"},
			groupElapsed: {Fg: "#bd93f9"},
			groupContext: {Fg: "#89b4fa"},
			groupTokens:  {Fg: "#94e2d5"},
			groupSpark:   {Fg: "#a6e3a1"},
			groupModel:   {Fg: "#cba6f7"},
		},
	}
}

// checkRow asserts the invariants every row has to satisfy whatever it says:
// it is one line, it fits the width the host gave us, and it survives the
// NDJSON round trip with both required string fields.
func checkRow(t *testing.T, row Row, columns int) string {
	t.Helper()

	if strings.ContainsAny(row.Content, "\n\r") {
		t.Errorf("content spans lines, which breaks the protocol: %q", row.Content)
	}
	if budget := Budget(columns); render.DisplayWidth(row.Content) > budget {
		t.Errorf("content is %d columns, budget is %d: %q",
			render.DisplayWidth(row.Content), budget, row.Content)
	}

	var buf bytes.Buffer
	if err := Encode(&buf, []Row{row}); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	line := buf.String()
	if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
		t.Errorf("want exactly one LF-terminated line, got %q", line)
	}

	var decoded map[string]any
	if err := gojson.Unmarshal([]byte(strings.TrimSuffix(line, "\n")), &decoded); err != nil {
		t.Fatalf("emitted line is not JSON: %v (%q)", err, line)
	}
	id, ok := decoded["id"].(string)
	if !ok {
		t.Fatalf(`want a string "id", got %#v`, decoded["id"])
	}
	content, ok := decoded["content"].(string)
	if !ok {
		t.Fatalf(`want a string "content", got %#v`, decoded["content"])
	}
	if id != row.ID || content != row.Content {
		t.Errorf("round trip changed the row: %q/%q", id, content)
	}
	return render.StripANSI(row.Content)
}

func TestRowsFullPayload(t *testing.T) {
	in, _, err := Parse(strings.NewReader(fullPayload))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	rows := Rows(in, testConfig("nerd-font"), renderAt(185))
	if len(rows) != 2 {
		t.Fatalf("Rows = %d, want one per task", len(rows))
	}

	want := []struct{ id, text string }{
		{"agent_01", "\uf04b reviewer: reading internal/render/align.go  3m05s 34% 68k ▁▂▄█ sonnet-4.5 [high]"},
		// No model resolved yet, so no context percentage; no tokens sampled
		// yet, so no count and no sparkline.
		{"agent_02", "\uf017 draft the migration  2m55s [32k]"},
	}
	for i, w := range want {
		if rows[i].ID != w.id {
			t.Errorf("row %d id = %q, want %q", i, rows[i].ID, w.id)
		}
		if got := checkRow(t, rows[i], in.Columns); got != w.text {
			t.Errorf("row %d =\n %q\nwant\n %q", i, got, w.text)
		}
	}
}

func TestRowsTable(t *testing.T) {
	tests := []struct {
		name    string
		columns int
		style   string
		task    Task
		want    []string
		omit    []string
	}{
		{
			name:    "model absent leaves no context percentage",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Label: "crunching",
				StartTime: startMs, TokenCount: 4200, TokenSamples: []int{4000, 4200},
			},
			want: []string{"crunching", "3m05s", "4.2k"},
			omit: []string{"%"},
		},
		{
			name:    "empty samples draw no sparkline",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Label: "crunching",
				StartTime: startMs, TokenCount: 4200, TokenSamples: []int{},
				Model: "claude-opus-4-5-20251101", ContextWindowSize: 200000,
			},
			want: []string{"crunching", "4.2k", "2%", "opus-4.5"},
		},
		{
			name:    "one sample draws no sparkline",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Label: "crunching",
				StartTime: startMs, TokenCount: 4200, TokenSamples: []int{4200},
			},
		},
		{
			name:    "named effort",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Label: "crunching", StartTime: startMs,
				Model: "claude-opus-4-5-20251101", Effort: &Effort{Level: "xhigh"},
			},
			want: []string{"opus-4.5", "[xhigh]"},
		},
		{
			name:    "integer effort reads as a budget",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Label: "crunching", StartTime: startMs,
				Effort: &Effort{Budget: 32000},
			},
			want: []string{"[32k]"},
		},
		{
			name:    "zero columns falls back to a usable width",
			columns: 0,
			task: Task{
				ID: "a", Status: "running", Name: "reviewer", Label: "auditing the width budget",
				StartTime: startMs, TokenCount: 68000, ContextWindowSize: 200000,
				Model: "claude-sonnet-4-5-20250929", Effort: &Effort{Level: "high"},
			},
			want: []string{"reviewer", "3m05s"},
		},
		{
			name:    "missing label falls back to the description",
			columns: 90,
			task: Task{
				ID: "a", Status: "running", Description: "review the render budget",
				StartTime: startMs,
			},
			want: []string{"review the render budget"},
		},
		{
			name:    "name alone is not repeated as the label",
			columns: 90,
			task:    Task{ID: "a", Status: "running", Name: "solo", StartTime: startMs},
			want:    []string{"solo"},
			omit:    []string{"solo: solo", ":"},
		},
		{
			name:    "narrow row keeps the label and sheds statistics",
			columns: 30,
			task: Task{
				ID: "a", Status: "running", Name: "reviewer",
				Label: "auditing the width budget of the renderer", StartTime: startMs,
				TokenCount: 68000, ContextWindowSize: 200000,
				Model: "claude-sonnet-4-5-20250929", Effort: &Effort{Level: "high"},
			},
			want: []string{"…"},
			omit: []string{"sonnet-4.5", "[high]"},
		},
		{
			name:    "a row narrower than the glyph still renders",
			columns: 3,
			task: Task{
				ID: "a", Status: "running", Name: "reviewer", Label: "auditing",
				StartTime: startMs,
			},
		},
		{
			name:    "plain style avoids Nerd Font glyphs",
			columns: 90,
			style:   "plain",
			task:    Task{ID: "a", Status: "running", Label: "crunching", StartTime: startMs},
			want:    []string{"> crunching"},
		},
		{
			name:    "a label longer than the row is truncated",
			columns: 60,
			task: Task{
				ID: "a", Status: "running", Label: strings.Repeat("long ", 60),
				StartTime: startMs,
			},
			want: []string{"…"},
		},
		{
			name:    "an unnamed task with nothing to say still names itself",
			columns: 90,
			task:    Task{ID: "a", Status: "running"},
			want:    []string{"agent"},
		},
		{
			// A summary is written by a model reading the user's files, so it
			// can be anything the terminal can display.
			name:    "a wide-glyph label is measured in columns",
			columns: 34,
			task: Task{
				ID: "a", Status: "running", Name: "审阅", Label: "重构渲染管线的宽度预算 🚀",
				StartTime: startMs, TokenCount: 68000, ContextWindowSize: 200000,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			style := tc.style
			if style == "" {
				style = "nerd-font"
			}
			in := &Input{Columns: tc.columns, Tasks: []Task{tc.task}}

			rows := Rows(in, testConfig(style), renderAt(185))
			if len(rows) != 1 {
				t.Fatalf("Rows = %d, want 1", len(rows))
			}
			text := checkRow(t, rows[0], tc.columns)

			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("row %q is missing %q", text, want)
				}
			}
			for _, omit := range tc.omit {
				if strings.Contains(text, omit) {
					t.Errorf("row %q should not contain %q", text, omit)
				}
			}
			if len(tc.task.TokenSamples) < 2 && strings.ContainsAny(text, string(sparkRunes)) {
				t.Errorf("row %q drew a sparkline from %v", text, tc.task.TokenSamples)
			}
		})
	}
}

func TestRowsStatuses(t *testing.T) {
	// Every status the host can report, plus one it cannot, so an added
	// status degrades to a marked row instead of a blank one.
	tests := []struct {
		status string
		plain  string
		nerd   string
	}{
		{"pending", "-", "\uf017"},
		{"running", ">", "\uf04b"},
		{"completed", "+", "\uf00c"},
		{"failed", "!", "\uf00d"},
		{"killed", "x", "\uf05e"},
		{"paused", "?", "\uf059"},
		{"", "?", "\uf059"},
	}
	for _, tc := range tests {
		t.Run("status "+tc.status, func(t *testing.T) {
			in := &Input{Columns: 80, Tasks: []Task{
				{ID: "a", Status: tc.status, Label: "work", StartTime: startMs},
			}}

			for style, want := range map[string]string{"plain": tc.plain, "nerd-font": tc.nerd} {
				rows := Rows(in, testConfig(style), renderAt(185))
				text := checkRow(t, rows[0], in.Columns)
				if !strings.HasPrefix(text, want+" work") {
					t.Errorf("%s row = %q, want it to start with %q", style, text, want)
				}
			}
		})
	}
}

func TestRowsSkipsTaskWithoutID(t *testing.T) {
	in := &Input{Columns: 80, Tasks: []Task{
		{Status: "running", Label: "no id"},
		{ID: "b", Status: "running", Label: "has one"},
	}}

	rows := Rows(in, testConfig("nerd-font"), renderAt(0))
	if len(rows) != 1 || rows[0].ID != "b" {
		t.Errorf("Rows = %+v, want only the task the host can match", rows)
	}
}

func TestRowsDegradesWithoutInputOrConfig(t *testing.T) {
	if rows := Rows(nil, testConfig("plain"), renderAt(0)); rows != nil {
		t.Errorf("Rows(nil) = %+v, want nil", rows)
	}
	rows := Rows(&Input{Columns: 80, Tasks: []Task{{ID: "a", Status: "running", Label: "work"}}}, nil, renderAt(0))
	if len(rows) != 1 || rows[0].Content == "" {
		t.Errorf("Rows without a config = %+v, want a rendered row", rows)
	}
}

func TestRowsNeverEmitEmptyContent(t *testing.T) {
	// Empty content hides the row, which is never what a rendered task means.
	for _, columns := range []int{0, 1, 2, 3, 8, 40, 200} {
		in := &Input{Columns: columns, Tasks: []Task{
			{ID: "a", Status: "running", Name: "reviewer", Label: "auditing", StartTime: startMs},
		}}
		rows := Rows(in, testConfig("nerd-font"), renderAt(185))
		if rows[0].Content == "" {
			t.Errorf("columns=%d produced an empty content, which hides the row", columns)
		}
		checkRow(t, rows[0], columns)
	}
}

func TestEncode(t *testing.T) {
	var buf bytes.Buffer
	rows := []Row{{ID: "a", Content: "first"}, {ID: "b", Content: "second"}}
	if err := Encode(&buf, rows); err != nil {
		t.Fatalf("Encode: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != len(rows) {
		t.Fatalf("wrote %d lines, want %d: %q", len(lines), len(rows), buf.String())
	}
	for i, line := range lines {
		var row Row
		if err := gojson.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("line %d is not JSON: %v", i, err)
		}
		if row != rows[i] {
			t.Errorf("line %d = %+v, want %+v", i, row, rows[i])
		}
	}

	buf.Reset()
	if err := Encode(&buf, nil); err != nil {
		t.Fatalf("Encode(nil): %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("Encode(nil) wrote %q, want nothing", buf.String())
	}
}

func TestBudget(t *testing.T) {
	tests := []struct {
		columns int
		want    int
	}{
		{0, fallbackWidth},
		{-1, fallbackWidth},
		{1, 1},
		{3, 1},
		{4, 2},
		{96, 94},
	}
	for _, tc := range tests {
		if got := Budget(tc.columns); got != tc.want {
			t.Errorf("Budget(%d) = %d, want %d", tc.columns, got, tc.want)
		}
	}
}
