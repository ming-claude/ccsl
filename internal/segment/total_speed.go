package segment

import "github.com/ming-claude/ccsl/internal/transcript"

// TotalSpeedSegment displays the session-average combined (input+output) token
// throughput, counting the same tokens as TokensTotalSegment.
type TotalSpeedSegment struct{}

func (s *TotalSpeedSegment) Name() string { return "total_speed" }

func (s *TotalSpeedSegment) Render(ctx *RenderContext) *SegmentOutput {
	return renderSpeed(ctx, func(us transcript.UsageStats) int { return us.Total() })
}
