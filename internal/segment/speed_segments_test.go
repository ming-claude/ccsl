package segment

import (
	"testing"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/transcript"
)

// speedCtx pairs a session-wide API duration with cumulative transcript usage.
// context_window carries only the latest request's tokens (as Claude Code
// sends it) and must not leak into the rate.
func speedCtx(apiMs int64) *RenderContext {
	return &RenderContext{
		Stdin: &input.StdinData{
			Cost: &input.Cost{TotalAPIDurationMs: apiMs},
			ContextWindow: &input.ContextWindow{
				TotalInputTokens:  50000,
				TotalOutputTokens: 200,
			},
		},
		Transcript: &transcript.TranscriptData{
			UsageStats: transcript.UsageStats{
				InputTokens:              1000,
				OutputTokens:             5000,
				CacheCreationInputTokens: 4000,
				CacheReadInputTokens:     95000,
			},
		},
	}
}

func TestSpeedSegments_FromTranscript(t *testing.T) {
	tests := []struct {
		name string
		seg  Segment
		want string
	}{
		{"output", &OutputSpeedSegment{}, "500 tok/s"}, // 5000 / 10s
		{"input", &InputSpeedSegment{}, "10.0k tok/s"}, // (1000+4000+95000) / 10s
		{"total", &TotalSpeedSegment{}, "10.5k tok/s"}, // 105000 / 10s
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.seg.Render(speedCtx(10000))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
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

func TestSpeedSegments_NoData(t *testing.T) {
	noTranscript := speedCtx(10000)
	noTranscript.Transcript = nil

	cases := map[string]*RenderContext{
		"zero duration": speedCtx(0),
		"no transcript": noTranscript,
		"no cost":       {Stdin: &input.StdinData{}, Transcript: &transcript.TranscriptData{}},
		"nil stdin":     {Transcript: &transcript.TranscriptData{}},
	}
	for name, ctx := range cases {
		for _, seg := range []Segment{&InputSpeedSegment{}, &OutputSpeedSegment{}, &TotalSpeedSegment{}} {
			out, err := seg.Render(ctx)
			if err != nil {
				t.Fatalf("%s/%s: unexpected error: %v", name, seg.Name(), err)
			}
			if out != nil {
				t.Errorf("%s/%s: expected nil, got %+v", name, seg.Name(), out)
			}
		}
	}
}
