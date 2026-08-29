package segment

import (
	"fmt"
)

// SessionCostSegment displays the total session cost in USD.
type SessionCostSegment struct{}

func (s *SessionCostSegment) Name() string { return "session_cost" }

func (s *SessionCostSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil {
		return nil
	}
	cost := stdin.Cost.TotalCostUSD
	if cost == 0 {
		return &SegmentOutput{Primary: "$0"}
	}
	return &SegmentOutput{Primary: fmt.Sprintf("$%.2f", cost)}
}
