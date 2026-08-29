package segment

import (
	"fmt"
)

// ContextPctSegment displays the context window used_percentage as-is.
type ContextPctSegment struct{}

func (s *ContextPctSegment) Name() string { return "context_pct" }

func (s *ContextPctSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.ContextWindow == nil || stdin.ContextWindow.UsedPercentage == nil {
		return nil
	}
	return &SegmentOutput{
		Primary: fmt.Sprintf("%d%%", *stdin.ContextWindow.UsedPercentage),
	}
}
