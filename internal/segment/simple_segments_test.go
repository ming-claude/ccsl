package segment

import (
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/render"
	"github.com/ming-claude/ccsl/internal/transcript"
)

func TestModelSegment(t *testing.T) {
	fastOn := true
	seg := &ModelSegment{}

	tests := []struct {
		name    string
		stdin   *input.StdinData
		wantNil bool
		want    string
	}{
		{
			name:    "nil stdin",
			stdin:   nil,
			wantNil: true,
		},
		{
			name:    "nil model",
			stdin:   &input.StdinData{},
			wantNil: true,
		},
		{
			name:  "display name",
			stdin: &input.StdinData{Model: &input.Model{ID: "claude-opus-4-20250514", DisplayName: "Claude Opus"}},
			want:  "Claude Opus",
		},
		{
			name:  "fallback to ID",
			stdin: &input.StdinData{Model: &input.Model{ID: "claude-opus-4-20250514"}},
			want:  "claude-opus-4-20250514",
		},
		{
			name:  "parens with effort folds in level and trims context",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7 (1M context)"}, Effort: &input.EffortInfo{Level: "xhigh"}},
			want:  "Opus 4.7 (1M | xhigh)",
		},
		{
			name:  "parens without effort only trims context",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7 (1M context)"}},
			want:  "Opus 4.7 (1M)",
		},
		{
			name:  "no parens with effort wraps in fresh parens",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7"}, Effort: &input.EffortInfo{Level: "xhigh"}},
			want:  "Opus 4.7 (xhigh)",
		},
		{
			name:  "no parens without effort unchanged",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7"}},
			want:  "Opus 4.7",
		},
		{
			name:  "fast mode joins effort inside existing parens",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7 (1M context)"}, Effort: &input.EffortInfo{Level: "xhigh"}, FastMode: &fastOn},
			want:  "Opus 4.7 (1M | xhigh | fast)",
		},
		{
			name:  "fast mode alone wraps in fresh parens",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7"}, FastMode: &fastOn},
			want:  "Opus 4.7 (fast)",
		},
		{
			name:  "bare context parens collapse",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7 (context)"}},
			want:  "Opus 4.7",
		},
		{
			name:  "empty effort level treated as absent",
			stdin: &input.StdinData{Model: &input.Model{DisplayName: "Opus 4.7 (1M context)"}, Effort: &input.EffortInfo{Level: ""}},
			want:  "Opus 4.7 (1M)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: tt.stdin}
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
}

func TestSessionCostSegment(t *testing.T) {
	seg := &SessionCostSegment{}

	tests := []struct {
		name    string
		cost    float64
		wantNil bool
		want    string
	}{
		{
			name: "zero cost",
			cost: 0,
			want: "$0",
		},
		{
			name: "normal cost",
			cost: 1.23,
			want: "$1.23",
		},
		{
			name: "small cost",
			cost: 0.01,
			want: "$0.01",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Stdin: &input.StdinData{Cost: &input.Cost{TotalCostUSD: tt.cost}},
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
}

func TestSessionClockSegment(t *testing.T) {
	seg := &SessionClockSegment{}

	tests := []struct {
		name string
		ms   int64
		want string
	}{
		{name: "hours and minutes", ms: 3661000, want: "1h1m"},
		{name: "minutes and seconds", ms: 125000, want: "2m5s"},
		{name: "seconds only", ms: 45000, want: "45s"},
		{name: "exact hour", ms: 3600000, want: "1h0m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Stdin: &input.StdinData{Cost: &input.Cost{TotalDurationMs: tt.ms}},
			}
			out := seg.Render(ctx)
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
		})
	}
}

func TestContextBarSegment(t *testing.T) {
	seg := &ContextBarSegment{}

	pct := 50
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			ContextWindow: &input.ContextWindow{UsedPercentage: &pct},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// Hardcoded width 10, 50% -> 5 filled + 5 empty = 10 display columns.
	if w := render.DisplayWidth(out.Primary); w != 10 {
		t.Errorf("expected 10 display width bar, got %d: %q", w, out.Primary)
	}
}

// used_percentage is null until the first API response and again after
// /compact. Before the first call the window is genuinely empty, so a 0% bar
// is the truth; after /compact it is not, and the transcript has to supply the
// figure instead.
func TestContextBarSegment_NullPercentage(t *testing.T) {
	seg := &ContextBarSegment{}

	t.Run("no api call yet draws an empty bar", func(t *testing.T) {
		ctx := &RenderContext{
			Stdin: &input.StdinData{ContextWindow: &input.ContextWindow{ContextWindowSize: 200000}},
		}
		out := seg.Render(ctx)
		if out == nil {
			t.Fatal("expected a bar: an untouched window is 0% full, not unknown")
		}
		if w := render.DisplayWidth(out.Primary); w != 10 {
			t.Errorf("bar is %d columns, want 10: %q", w, out.Primary)
		}
	})

	t.Run("after compact the transcript supplies the figure", func(t *testing.T) {
		ctx := &RenderContext{
			Stdin: &input.StdinData{ContextWindow: &input.ContextWindow{ContextWindowSize: 200000}},
			Transcript: &transcript.TranscriptData{
				LastTurn: transcript.TurnUsage{InputTokens: 100000},
			},
		}
		out := seg.Render(ctx)
		if out == nil {
			t.Fatal("expected a bar built from the transcript")
		}
		if !strings.Contains(out.Primary, "\u2588") {
			t.Errorf("bar shows nothing filled at 50%%: %q", out.Primary)
		}
	})

	t.Run("no window size is unknowable", func(t *testing.T) {
		ctx := &RenderContext{Stdin: &input.StdinData{ContextWindow: &input.ContextWindow{}}}
		if out := seg.Render(ctx); out != nil {
			t.Errorf("expected nil without a window size, got %+v", out)
		}
	})
}

func TestNilGracefulDegradation(t *testing.T) {
	segments := []Segment{
		&ModelSegment{},
		&OutputStyleSegment{},
		&VimModeSegment{},
		&SessionNameSegment{},
		&SessionIDSegment{},
		&SessionClockSegment{},
		&SessionCostSegment{},
		&ContextBarSegment{},
		&ContextLengthSegment{},
		&TokensInputSegment{},
		&TokensOutputSegment{},
		&TokensCachedSegment{},
		&TokensTotalSegment{},
		&LinesAddedSegment{},
		&LinesRemovedSegment{},
		&CWDSegment{},
		&GitWorktreeSegment{},
		&ContextPctSegment{},
	}

	for _, seg := range segments {
		t.Run(seg.Name()+"_nil_stdin", func(t *testing.T) {
			ctx := &RenderContext{Stdin: nil}
			out := seg.Render(ctx)
			if out != nil {
				t.Errorf("expected nil output for %s with nil stdin, got %+v", seg.Name(), out)
			}
		})
	}
}

func TestCWDSegment(t *testing.T) {
	seg := &CWDSegment{}

	tests := []struct {
		name    string
		stdin   *input.StdinData
		wantNil bool
		want    string
	}{
		{
			name:  "default depth 2",
			stdin: &input.StdinData{CWD: "/home/user/project/foo/bar"},
			want:  "foo/bar",
		},
		{
			name:  "short path",
			stdin: &input.StdinData{CWD: "/home"},
			want:  "/home",
		},
		{
			name:  "3 parts with root slash",
			stdin: &input.StdinData{CWD: "/foo/bar"},
			want:  "foo/bar",
		},
		{
			// The git fetch falls back to the workspace copy; this must too,
			// or the row shows a branch with no directory beside it.
			name:  "falls back to workspace current_dir",
			stdin: &input.StdinData{Workspace: &input.Workspace{CurrentDir: "/srv/app/api"}},
			want:  "app/api",
		},
		{
			name:    "no directory anywhere",
			stdin:   &input.StdinData{Workspace: &input.Workspace{}},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := seg.Render(&RenderContext{Stdin: tt.stdin})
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
}

func TestTokensFormatting(t *testing.T) {
	tests := []struct {
		name  string
		value int
		want  string
	}{
		{name: "hundreds of millions", value: 123456000, want: "123M"},
		{name: "tens of millions", value: 84395000, want: "84.4M"},
		{name: "millions", value: 8439500, want: "8.44M"},
		{name: "exact million", value: 1000000, want: "1M"},
		{name: "hundreds of thousands", value: 123000, want: "123k"},
		{name: "large value", value: 12300, want: "12.3k"},
		{name: "exact thousand", value: 1000, want: "1k"},
		{name: "small value", value: 500, want: "500"},
		{name: "zero", value: 0, want: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatTokens(tt.value)
			if got != tt.want {
				t.Errorf("formatTokens(%d) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestGitWorktreeSegment(t *testing.T) {
	seg := &GitWorktreeSegment{}

	tests := []struct {
		name    string
		stdin   *input.StdinData
		wantNil bool
		want    string
	}{
		{
			name:    "nil worktree",
			stdin:   &input.StdinData{},
			wantNil: true,
		},
		{
			name:    "empty name",
			stdin:   &input.StdinData{Worktree: &input.WorktreeInfo{}},
			wantNil: true,
		},
		{
			name:  "name and branch",
			stdin: &input.StdinData{Worktree: &input.WorktreeInfo{Name: "feature", Branch: "feat/abc"}},
			want:  "feature (feat/abc)",
		},
		{
			name:  "name only",
			stdin: &input.StdinData{Worktree: &input.WorktreeInfo{Name: "feature"}},
			want:  "feature",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: tt.stdin}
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
}

func TestContextPctSegment(t *testing.T) {
	seg := &ContextPctSegment{}

	tests := []struct {
		name    string
		pct     *int
		wantNil bool
		want    string
	}{
		{name: "low usage", pct: intPtr(3), want: "3%"},
		{name: "mid range", pct: intPtr(27), want: "27%"},
		{name: "high usage", pct: intPtr(80), want: "80%"},
		{name: "zero is a real reading", pct: intPtr(0), want: "0%"},
		{name: "null means no data yet", pct: nil, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Stdin: &input.StdinData{
					ContextWindow: &input.ContextWindow{UsedPercentage: tt.pct},
				},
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
}

func intPtr(v int) *int { return &v }

func TestContextLengthSegment(t *testing.T) {
	seg := &ContextLengthSegment{}

	tests := []struct {
		name    string
		cw      *input.ContextWindow
		wantNil bool
		want    string
	}{
		{
			name: "current usage present",
			cw: &input.ContextWindow{
				ContextWindowSize: 200000,
				CurrentUsage: &input.CurrentUsage{
					InputTokens:              57,
					OutputTokens:             9230,
					CacheCreationInputTokens: 10120,
					CacheReadInputTokens:     30389,
				},
			},
			// input + both cache figures; output is not context.
			want: "40.6k/200k",
		},
		{
			// Before the first API call the window really is empty. The
			// session totals are lifetime counters and must not be mistaken
			// for occupancy, which is why they are set high here.
			name: "no api call yet reads as empty",
			cw: &input.ContextWindow{
				ContextWindowSize: 200000,
				TotalInputTokens:  900000,
				TotalOutputTokens: 50000,
			},
			want: "0/200k",
		},
		{
			name:    "no window size",
			cw:      &input.ContextWindow{CurrentUsage: &input.CurrentUsage{InputTokens: 100}},
			wantNil: true,
		},
		{name: "no context window", cw: nil, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: &input.StdinData{ContextWindow: tt.cw}}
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
}

func TestSessionIDSegment(t *testing.T) {
	seg := &SessionIDSegment{}

	tests := []struct {
		name    string
		id      string
		wantNil bool
		want    string
	}{
		{name: "empty", id: "", wantNil: true},
		{name: "short id", id: "abc", want: "abc"},
		{name: "long id", id: "abcdef1234567890", want: "abcdef12"},
		{name: "exact 8", id: "12345678", want: "12345678"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: &input.StdinData{SessionID: tt.id}}
			out := seg.Render(ctx)
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil, got %+v", out)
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
}

func TestFastModeSegment(t *testing.T) {
	seg := &FastModeSegment{}
	on, off := true, false
	model := &input.Model{DisplayName: "Opus 4.7"}

	// The tag rides in the model name, so on its own the child stays quiet.
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{Model: model, FastMode: &on}}); out != nil {
		t.Errorf("fast mode on beside a model name: expected nil, got %+v", out)
	}
	// With the name hidden, or absent, the mode still shows.
	hidden := &RenderContext{
		Stdin:    &input.StdinData{Model: model, FastMode: &on},
		Disabled: map[string]bool{"model.model": true},
	}
	if out := seg.Render(hidden); out == nil || out.Primary != "fast" {
		t.Errorf("model child disabled: got %+v, want Primary %q", out, "fast")
	}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{FastMode: &on}}); out == nil || out.Primary != "fast" {
		t.Errorf("no model: got %+v, want Primary %q", out, "fast")
	}
	// Not fast is the normal state, and an older Claude Code says nothing at all.
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{FastMode: &off}}); out != nil {
		t.Errorf("fast mode off: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{}}); out != nil {
		t.Errorf("fast mode unreported: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}

func TestModelGroup_FastModeSwitch(t *testing.T) {
	on := true
	stdin := &input.StdinData{
		Model:    &input.Model{DisplayName: "Opus 4.7 (1M context)"},
		Effort:   &input.EffortInfo{Level: "xhigh"},
		FastMode: &on,
	}
	g := &ModelGroup{}

	if out := g.Render(&RenderContext{Stdin: stdin}); out == nil || out.Primary != "Opus 4.7 (1M | xhigh | fast)" {
		t.Errorf("fast mode on: got %+v, want the tag inside the parens exactly once", out)
	}
	off := &RenderContext{Stdin: stdin, Disabled: map[string]bool{"model.fast_mode": true}}
	if out := g.Render(off); out == nil || out.Primary != "Opus 4.7 (1M | xhigh)" {
		t.Errorf("model.fast_mode disabled: got %+v, want no fast tag", out)
	}
}

func TestThinkingSegment(t *testing.T) {
	seg := &ThinkingSegment{}

	stdin := &input.StdinData{Thinking: &input.ThinkingInfo{Enabled: false}}
	if out := seg.Render(&RenderContext{Stdin: stdin}); out == nil || out.Primary != "think off" {
		t.Errorf("thinking off: got %+v, want Primary %q", out, "think off")
	}
	// Thinking on is the default, so it is not worth a cell.
	stdin = &input.StdinData{Thinking: &input.ThinkingInfo{Enabled: true}}
	if out := seg.Render(&RenderContext{Stdin: stdin}); out != nil {
		t.Errorf("thinking on: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{}}); out != nil {
		t.Errorf("thinking unreported: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}

func TestPRNumberSegment(t *testing.T) {
	seg := &PRNumberSegment{}

	tests := []struct {
		name    string
		pr      *input.PRInfo
		wantNil bool
		want    string
	}{
		{name: "no pr", pr: nil, wantNil: true},
		{name: "no number", pr: &input.PRInfo{URL: "https://example.test/pull/0"}, wantNil: true},
		{name: "github pull request", pr: &input.PRInfo{Number: 1234}, want: "#1234"},
		{name: "gitlab merge request", pr: &input.PRInfo{Number: 1234, Kind: "mr"}, want: "!1234"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := seg.Render(&RenderContext{Stdin: &input.StdinData{PR: tt.pr}})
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

	// With a URL the number is wrapped in a hyperlink, so the text is carried
	// rather than equal.
	withURL := &input.PRInfo{Number: 7, URL: "https://github.com/o/r/pull/7"}
	out := seg.Render(&RenderContext{Stdin: &input.StdinData{PR: withURL}})
	if out == nil || !strings.Contains(out.Primary, "#7") {
		t.Errorf("expected the number inside the hyperlink, got %+v", out)
	}
	if out != nil && !strings.Contains(out.Primary, withURL.URL) {
		t.Errorf("expected the URL inside the hyperlink, got %q", out.Primary)
	}
}

func TestPRReviewSegment(t *testing.T) {
	seg := &PRReviewSegment{}

	tests := []struct {
		name      string
		state     string
		wantNil   bool
		want      string
		wantColor string
	}{
		{name: "approved", state: input.ReviewApproved, want: "approved", wantColor: "#3fb950"},
		{name: "changes requested", state: input.ReviewChangesRequested, want: "changes", wantColor: "#f85149"},
		{name: "pending", state: input.ReviewPending, want: "pending", wantColor: "#d29922"},
		{name: "draft", state: input.ReviewDraft, want: "draft", wantColor: "#8b949e"},
		{name: "empty state", state: "", wantNil: true},
		{name: "unknown state", state: "merged", wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdin := &input.StdinData{PR: &input.PRInfo{Number: 1, ReviewState: tt.state}}
			out := seg.Render(&RenderContext{Stdin: stdin})
			if tt.wantNil {
				if out != nil {
					t.Fatalf("expected nil output, got %+v", out)
				}
				return
			}
			if out == nil {
				t.Fatal("expected non-nil output")
			}
			if out.Primary != tt.want || out.Color != tt.wantColor {
				t.Errorf("got (%q, %q), want (%q, %q)", out.Primary, out.Color, tt.want, tt.wantColor)
			}
		})
	}

	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{}}); out != nil {
		t.Errorf("no pr: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}

func TestRepoSegment(t *testing.T) {
	seg := &RepoSegment{}

	tests := []struct {
		name    string
		ws      *input.Workspace
		wantNil bool
		want    string
	}{
		{name: "no workspace", ws: nil, wantNil: true},
		{name: "no repo", ws: &input.Workspace{}, wantNil: true},
		{name: "incomplete repo", ws: &input.Workspace{Repo: &input.Repo{Host: "github.com", Owner: "o"}}, wantNil: true},
		{
			name: "github host is implied",
			ws:   &input.Workspace{Repo: &input.Repo{Host: "github.com", Owner: "anthropics", Name: "claude-code"}},
			want: "anthropics/claude-code",
		},
		{
			name: "other host is shown",
			ws:   &input.Workspace{Repo: &input.Repo{Host: "gitlab.example.test", Owner: "team", Name: "svc"}},
			want: "gitlab.example.test/team/svc",
		},
		{
			name: "no host",
			ws:   &input.Workspace{Repo: &input.Repo{Owner: "team", Name: "svc"}},
			want: "team/svc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := seg.Render(&RenderContext{Stdin: &input.StdinData{Workspace: tt.ws}})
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
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}

func TestGitWorktreeNameSegment(t *testing.T) {
	seg := &GitWorktreeNameSegment{}

	ws := &input.Workspace{GitWorktree: "overhaul"}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{Workspace: ws}}); out == nil || out.Primary != "overhaul" {
		t.Errorf("got %+v, want Primary %q", out, "overhaul")
	}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{Workspace: &input.Workspace{}}}); out != nil {
		t.Errorf("not a linked worktree: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{Stdin: &input.StdinData{}}); out != nil {
		t.Errorf("no workspace: expected nil, got %+v", out)
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}

func TestCompactHeadroomSegment(t *testing.T) {
	tests := []struct {
		name    string
		seg     *CompactHeadroomSegment
		cw      *input.ContextWindow
		wantNil bool
		want    string
	}{
		{
			name: "headroom left",
			seg:  &CompactHeadroomSegment{},
			cw: &input.ContextWindow{
				ContextWindowSize: 200_000,
				CurrentUsage:      &input.CurrentUsage{CacheReadInputTokens: 100_000},
			},
			// 200000 - 33000 - 100000
			want: "67k",
		},
		{
			name: "past the threshold",
			seg:  &CompactHeadroomSegment{},
			cw: &input.ContextWindow{
				ContextWindowSize: 200_000,
				CurrentUsage:      &input.CurrentUsage{CacheReadInputTokens: 180_000},
			},
			want: "over",
		},
		{
			name: "custom reserve",
			seg:  &CompactHeadroomSegment{ReserveTokens: 50_000},
			cw: &input.ContextWindow{
				ContextWindowSize: 200_000,
				CurrentUsage:      &input.CurrentUsage{InputTokens: 100_000},
			},
			want: "50k",
		},
		{
			name:    "reserve wider than the window",
			seg:     &CompactHeadroomSegment{ReserveTokens: 300_000},
			cw:      &input.ContextWindow{ContextWindowSize: 200_000, CurrentUsage: &input.CurrentUsage{}},
			wantNil: true,
		},
		{
			name:    "no current usage",
			seg:     &CompactHeadroomSegment{},
			cw:      &input.ContextWindow{ContextWindowSize: 200_000},
			wantNil: true,
		},
		{name: "no context window", seg: &CompactHeadroomSegment{}, cw: nil, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := tt.seg.Render(&RenderContext{Stdin: &input.StdinData{ContextWindow: tt.cw}})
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

	if out := (&CompactHeadroomSegment{}).Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}
