package segment

import "github.com/ming-claude/ccsl/internal/transcript"

// InputSpeedSegment displays the session-average input-side token throughput
// (fresh input plus cache writes and reads).
type InputSpeedSegment struct{}

func (s *InputSpeedSegment) Name() string         { return "input_speed" }
func (s *InputSpeedSegment) DefaultTitle() string { return "" }
func (s *InputSpeedSegment) DefaultIcon(m StyleMode) string {
	return resolveIcon("input_speed", m)
}
func (s *InputSpeedSegment) DefaultPriority() int { return 4 }

func (s *InputSpeedSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	return renderSpeed(ctx, func(us transcript.UsageStats) int {
		return us.InputTokens + us.CacheCreationInputTokens + us.CacheReadInputTokens
	})
}
