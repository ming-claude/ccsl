package segment

import (
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/autocompact"
	"github.com/ming-claude/ccsl/internal/input"
)

func TestContextGroup_FullRender(t *testing.T) {
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			ContextWindow: &input.ContextWindow{
				TotalInputTokens:  5000,
				TotalOutputTokens: 1000,
				ContextWindowSize: 200000,
				UsedPercentage:    intPtr(42),
				CurrentUsage: &input.CurrentUsage{
					InputTokens:              3000,
					OutputTokens:             500,
					CacheCreationInputTokens: 200,
					CacheReadInputTokens:     300,
				},
			},
		},
		Style: StylePlain,
	}

	g := &ContextGroup{}
	out := g.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}

	// Should contain percentage.
	if !strings.Contains(out.Primary, "42%") {
		t.Errorf("expected output to contain '42%%', got %q", out.Primary)
	}
	// Should contain the length fraction (e.g., "4k/200k").
	if !strings.Contains(out.Primary, "/") {
		t.Errorf("expected output to contain '/' for length, got %q", out.Primary)
	}
}

func TestContextGroup_DisablePct(t *testing.T) {
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			ContextWindow: &input.ContextWindow{
				TotalInputTokens:  5000,
				TotalOutputTokens: 1000,
				ContextWindowSize: 200000,
				UsedPercentage:    intPtr(42),
			},
		},
		Style: StylePlain,
		Disabled: map[string]bool{
			"context.pct": true,
		},
	}

	g := &ContextGroup{}
	out := g.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}

	if strings.Contains(out.Primary, "%") {
		t.Errorf("expected output not to contain '%%' when pct disabled, got %q", out.Primary)
	}
}

func TestContextGroup_NilStdin(t *testing.T) {
	ctx := &RenderContext{
		Style: StylePlain,
	}

	g := &ContextGroup{}
	out := g.Render(ctx)
	if out != nil {
		t.Fatalf("expected nil output, got %+v", out)
	}
}

func TestContextGroup_AutoCompactWindow(t *testing.T) {
	cw := func() *input.ContextWindow {
		return &input.ContextWindow{
			TotalInputTokens:  116000,
			TotalOutputTokens: 500,
			ContextWindowSize: 1000000,
			UsedPercentage:    intPtr(12),
			CurrentUsage: &input.CurrentUsage{
				InputTokens:              2000,
				OutputTokens:             500,
				CacheCreationInputTokens: 4000,
				CacheReadInputTokens:     110000,
			},
		}
	}
	tests := []struct {
		name string
		ac   *autocompact.Window
		want string
	}{
		{"no window keeps payload", nil, "12% 116k/1M"},
		{"window below model re-measures", &autocompact.Window{Tokens: 500000, Source: autocompact.SourceSettings}, "23% 116k/500k"},
		{"window above model is capped by it", &autocompact.Window{Tokens: 2000000, Source: autocompact.SourceEnv}, "12% 116k/1M"},
		{"usage past window clamps at 100", &autocompact.Window{Tokens: 100000, Source: autocompact.SourceEnv}, "100% 116k/100k"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{
				Stdin:       &input.StdinData{ContextWindow: cw()},
				AutoCompact: tt.ac,
				Style:       StylePlain,
				Disabled:    map[string]bool{"context.bar": true, "context.compact_headroom": true},
			}
			out := (&ContextGroup{}).Render(ctx)
			if out == nil {
				t.Fatal("Render() = nil")
			}
			if out.Primary != tt.want {
				t.Errorf("got %q, want %q", out.Primary, tt.want)
			}
		})
	}
}

// Compaction fires relative to the effective window, so the headroom countdown
// must shrink with an auto-compact window, not keep counting toward 1M.
func TestCompactHeadroom_AutoCompactWindow(t *testing.T) {
	cw := &input.ContextWindow{
		ContextWindowSize: 1000000,
		CurrentUsage:      &input.CurrentUsage{InputTokens: 116000},
	}
	tests := []struct {
		name string
		ac   *autocompact.Window
		want string
	}{
		{"model window", nil, formatTokens(1000000 - defaultCompactReserveTokens - 116000)},
		{"capped window", &autocompact.Window{Tokens: 500000, Source: autocompact.SourceAuto}, formatTokens(500000 - defaultCompactReserveTokens - 116000)},
		{"capped below usage", &autocompact.Window{Tokens: 100000, Source: autocompact.SourceEnv}, "over"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: &input.StdinData{ContextWindow: cw}, AutoCompact: tt.ac}
			out := (&CompactHeadroomSegment{}).Render(ctx)
			if out == nil || out.Primary != tt.want {
				t.Errorf("got %+v, want Primary %q", out, tt.want)
			}
		})
	}
}
