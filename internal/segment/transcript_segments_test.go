package segment

import (
	"testing"
	"unicode/utf8"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/transcript"
)

func TestToolStats(t *testing.T) {
	seg := &ToolStatsSegment{}
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ToolStats: map[string]int{
				"Read": 5,
				"Edit": 2,
				"Bash": 3,
			},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// Sorted by count desc, then name asc.
	want := "Read \u00d75  Bash \u00d73  Edit \u00d72"
	if out.Primary != want {
		t.Errorf("got %q, want %q", out.Primary, want)
	}
}

func TestToolStats_Empty(t *testing.T) {
	seg := &ToolStatsSegment{}
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ToolStats: map[string]int{},
		},
	}
	out := seg.Render(ctx)
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestToolStats_TieBreak(t *testing.T) {
	seg := &ToolStatsSegment{}
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ToolStats: map[string]int{
				"Grep": 2,
				"Glob": 2,
			},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// Same count: sorted alphabetically.
	want := "Glob \u00d72  Grep \u00d72"
	if out.Primary != want {
		t.Errorf("got %q, want %q", out.Primary, want)
	}
}

func TestLiveGroup_Empty(t *testing.T) {
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{},
		Disabled:   map[string]bool{},
	}
	g := &LiveGroup{}
	out := g.Render(ctx)
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestTokensFromTranscript(t *testing.T) {
	us := transcript.UsageStats{
		InputTokens:              12300,
		OutputTokens:             8100,
		CacheCreationInputTokens: 500,
		CacheReadInputTokens:     1600,
	}
	td := &transcript.TranscriptData{UsageStats: us}
	ctx := &RenderContext{Transcript: td}

	tests := []struct {
		name string
		seg  Segment
		want string
	}{
		{"input", &TokensInputSegment{}, "12.3k"},
		{"output", &TokensOutputSegment{}, "8.1k"},
		{"cached", &TokensCachedSegment{}, "2.1k"},                                // 500+1600
		{"total", &TokensTotalSegment{}, formatTokens(12300 + 8100 + 500 + 1600)}, // 22.5k
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := tt.seg.Render(ctx)
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
		})
	}
}

func TestTokensFromTranscript_NilTranscript(t *testing.T) {
	ctx := &RenderContext{Transcript: nil}
	segments := []Segment{
		&TokensInputSegment{},
		&TokensOutputSegment{},
		&TokensCachedSegment{},
		&TokensTotalSegment{},
	}
	for _, seg := range segments {
		t.Run(seg.Name(), func(t *testing.T) {
			out := seg.Render(ctx)
			if out != nil {
				t.Errorf("expected nil output, got %+v", out)
			}
		})
	}
}

func TestTokensFromTranscript_ZeroUsage(t *testing.T) {
	td := &transcript.TranscriptData{}
	ctx := &RenderContext{Transcript: td}

	out := (&TokensInputSegment{}).Render(ctx)
	if out == nil || out.Primary != "0" {
		t.Errorf("expected '0', got %+v", out)
	}
}

func TestServedModelSegment(t *testing.T) {
	seg := &ServedModelSegment{}

	tests := []struct {
		name     string
		served   string
		configID string
		wantNil  bool
		want     string
	}{
		{
			name:     "rerouted session names the model that answered",
			served:   "claude-fable-5",
			configID: "claude-opus-5",
			want:     "claude-fable-5",
		},
		{
			name:     "agreement is silent",
			served:   "claude-opus-5",
			configID: "claude-opus-5",
			wantNil:  true,
		},
		{
			// The configured id carries the long-context marker; the
			// transcript records the model without it.
			name:     "long-context suffix is not a drift",
			served:   "claude-opus-5",
			configID: "claude-opus-5[1m]",
			wantNil:  true,
		},
		{
			name:     "drift while on long context",
			served:   "claude-fable-5",
			configID: "claude-opus-5[1m]",
			want:     "claude-fable-5",
		},
		{name: "no served model", served: "", configID: "claude-opus-5", wantNil: true},
		{name: "nothing to compare against", served: "claude-fable-5", configID: "", wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Transcript: &transcript.TranscriptData{ServedModel: tt.served},
				Stdin:      &input.StdinData{Model: &input.Model{ID: tt.configID}},
			}
			out := seg.Render(ctx)
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil output, got %+v", out)
				}
				return
			}
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
			if out.Color == "" {
				t.Error("expected a warning colour on the drift badge")
			}
		})
	}

	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("no transcript: expected nil, got %+v", out)
	}
	td := &transcript.TranscriptData{ServedModel: "claude-fable-5"}
	if out := seg.Render(&RenderContext{Transcript: td}); out != nil {
		t.Errorf("no stdin: expected nil, got %+v", out)
	}
}

func TestPermissionModeSegment(t *testing.T) {
	seg := &PermissionModeSegment{}

	tests := []struct {
		name    string
		mode    string
		wantNil bool
		want    string
	}{
		{name: "plan", mode: "plan", want: "plan"},
		{name: "accept edits", mode: "acceptEdits", want: "accept"},
		{name: "bypass permissions", mode: "bypassPermissions", want: "bypass"},
		{name: "auto", mode: "auto", want: "auto"},
		{name: "dont ask", mode: "dontAsk", want: "dont-ask"},
		{name: "default is the ordinary state", mode: "default", wantNil: true},
		{name: "absent", mode: "", wantNil: true},
		{name: "unknown mode is shown as written", mode: "somethingNew", want: "somethingNew"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Transcript: &transcript.TranscriptData{PermissionMode: tt.mode}}
			out := seg.Render(ctx)
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil output, got %+v", out)
				}
				return
			}
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
		})
	}

	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("no transcript: expected nil, got %+v", out)
	}
}

func TestToolActiveSegment(t *testing.T) {
	seg := &ToolActiveSegment{}

	tests := []struct {
		name    string
		tools   []transcript.ToolInfo
		wantNil bool
		want    string
	}{
		{
			name:  "tool with context",
			tools: []transcript.ToolInfo{{Name: "Bash", Context: "ls -la /tmp"}},
			want:  "Bash: ls -la /tmp",
		},
		{
			name:  "tool without context",
			tools: []transcript.ToolInfo{{Name: "TodoWrite"}},
			want:  "TodoWrite",
		},
		{
			// ActiveTools is newest first, so the head is what is running now.
			name: "newest of several",
			tools: []transcript.ToolInfo{
				{Name: "Bash", Context: "go test"},
				{Name: "Read", Context: "file.go"},
			},
			want: "Bash: go test",
		},
		{name: "nothing running", tools: nil, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Transcript: &transcript.TranscriptData{ActiveTools: tt.tools}}
			out := seg.Render(ctx)
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil output, got %+v", out)
				}
				return
			}
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
			// The context arrives whole; the width budget, not this segment,
			// decides how much of it fits.
			if !out.IsVariable {
				t.Error("expected IsVariable=true")
			}
		})
	}

	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("no transcript: expected nil, got %+v", out)
	}
}

// A multibyte command must survive intact: a byte-sliced one renders a
// replacement character and confuses the width budget.
func TestToolActiveSegment_MultibyteContext(t *testing.T) {
	cmd := "git commit -m \"修复状态栏宽度预算\""
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ActiveTools: []transcript.ToolInfo{{Name: "Bash", Context: cmd}},
		},
	}
	out := (&ToolActiveSegment{}).Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	if !utf8.ValidString(out.Primary) {
		t.Errorf("invalid UTF-8 in %q", out.Primary)
	}
	if out.Primary != "Bash: "+cmd {
		t.Errorf("got %q, want %q", out.Primary, "Bash: "+cmd)
	}
}

func TestTodoProgressSegment(t *testing.T) {
	seg := &TodoProgressSegment{}

	tests := []struct {
		name    string
		tasks   []transcript.Task
		done    int
		wantNil bool
		want    string
	}{
		{
			name: "active task uses its active form",
			tasks: []transcript.Task{
				{Subject: "Task A", Status: "completed"},
				{Subject: "Migrate leaves", ActiveForm: "Migrating leaves", Status: "in_progress"},
				{Subject: "Task C", Status: "pending"},
			},
			done: 1,
			want: "Migrating leaves (1/3)",
		},
		{
			name: "falls back to the subject",
			tasks: []transcript.Task{
				{Subject: "Migrate leaves", Status: "in_progress"},
			},
			want: "Migrate leaves (0/1)",
		},
		{
			name: "nothing in progress leaves the count",
			tasks: []transcript.Task{
				{Subject: "Task A", Status: "completed"},
				{Subject: "Task B", Status: "pending"},
			},
			done: 1,
			want: "(1/2)",
		},
		{name: "no task list", tasks: nil, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Transcript: &transcript.TranscriptData{Tasks: tt.tasks, TasksDone: tt.done},
			}
			out := seg.Render(ctx)
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil output, got %+v", out)
				}
				return
			}
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
		})
	}

	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("no transcript: expected nil, got %+v", out)
	}
}

func TestThinkingTokensSegment(t *testing.T) {
	seg := &ThinkingTokensSegment{}

	td := &transcript.TranscriptData{LastTurn: transcript.TurnUsage{ThinkingTokens: 7195}}
	if out := seg.Render(&RenderContext{Transcript: td}); out == nil || out.Primary != "7.2k" {
		t.Errorf("got %+v, want Primary %q", out, "7.2k")
	}
	if out := seg.Render(&RenderContext{Transcript: &transcript.TranscriptData{}}); out != nil {
		t.Errorf("no thinking on the last turn: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("no transcript: expected nil, got %+v", out)
	}
}

func TestLiveGroup_ActiveTool(t *testing.T) {
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ActiveTools: []transcript.ToolInfo{{Name: "Bash", Context: "go test"}},
		},
		Disabled: map[string]bool{},
	}
	out := (&LiveGroup{}).Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	if out.Primary != "Bash: go test" {
		t.Errorf("got %q, want %q", out.Primary, "Bash: go test")
	}
	if !out.IsVariable {
		t.Error("expected IsVariable=true")
	}
}

func TestActivityGroup_StatsAndTasks(t *testing.T) {
	ctx := &RenderContext{
		Transcript: &transcript.TranscriptData{
			ToolStats: map[string]int{"Read": 3, "Edit": 1},
			Tasks: []transcript.Task{
				{Subject: "Fix bug", ActiveForm: "Fixing bug", Status: "in_progress"},
				{Subject: "Add tests", Status: "completed"},
			},
			TasksDone: 1,
		},
		Disabled: map[string]bool{},
	}
	out := (&ActivityGroup{}).Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	want := "Read ×3  Edit ×1  Fixing bug (1/2)"
	if out.Primary != want {
		t.Errorf("got %q, want %q", out.Primary, want)
	}
	if !out.IsVariable {
		t.Error("expected IsVariable=true")
	}
}
