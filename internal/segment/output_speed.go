package segment

import (
	"fmt"

	"github.com/ming-claude/ccsl/internal/transcript"
)

// OutputSpeedSegment displays the session-average output token throughput.
type OutputSpeedSegment struct{}

func (s *OutputSpeedSegment) Name() string         { return "output_speed" }
func (s *OutputSpeedSegment) DefaultTitle() string { return "" }
func (s *OutputSpeedSegment) DefaultIcon(m StyleMode) string {
	return resolveIcon("output_speed", m)
}
func (s *OutputSpeedSegment) DefaultPriority() int { return 6 }

func (s *OutputSpeedSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	return renderSpeed(ctx, func(us transcript.UsageStats) int { return us.OutputTokens })
}

// renderSpeed divides the session's cumulative tokens (picked from the
// transcript) by the cumulative API time from stdin cost.
//
// The token count must come from the transcript: Claude Code's
// context_window.total_input_tokens / total_output_tokens describe only the
// latest request (the current context), not the session, so pairing them with
// the session-wide total_api_duration_ms would understate the rate.
func renderSpeed(ctx *RenderContext, pick func(transcript.UsageStats) int) (*SegmentOutput, error) {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil || ctx.Transcript == nil {
		return nil, nil
	}
	if stdin.Cost.TotalAPIDurationMs <= 0 {
		return nil, nil
	}
	tokens := float64(pick(ctx.Transcript.UsageStats))
	seconds := float64(stdin.Cost.TotalAPIDurationMs) / 1000.0
	return &SegmentOutput{Primary: formatSpeed(tokens / seconds)}, nil
}

// formatSpeed formats a token/s rate as "X tok/s" or "X.Xk tok/s".
func formatSpeed(tokPerSec float64) string {
	if tokPerSec >= 1000 {
		return fmt.Sprintf("%.1fk tok/s", tokPerSec/1000)
	}
	return fmt.Sprintf("%.0f tok/s", tokPerSec)
}
