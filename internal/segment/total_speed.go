package segment

import "github.com/ming-claude/ccsl/internal/transcript"

// TotalSpeedSegment displays the session-average combined (input+output) token
// throughput, counting the same tokens as TokensTotalSegment.
type TotalSpeedSegment struct{}

func (s *TotalSpeedSegment) Name() string         { return "total_speed" }
func (s *TotalSpeedSegment) DefaultTitle() string { return "" }
func (s *TotalSpeedSegment) DefaultIcon(m StyleMode) string {
	return resolveIcon("total_speed", m)
}
func (s *TotalSpeedSegment) DefaultPriority() int { return 4 }

func (s *TotalSpeedSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	return renderSpeed(ctx, func(us transcript.UsageStats) int {
		return us.InputTokens + us.OutputTokens + us.CacheCreationInputTokens + us.CacheReadInputTokens
	})
}
