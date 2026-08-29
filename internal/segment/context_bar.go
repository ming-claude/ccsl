package segment

import (
	"github.com/ming-claude/ccsl/internal/render"
)

// ContextBarSegment displays a progress bar for context window usage.
type ContextBarSegment struct{}

func (s *ContextBarSegment) Name() string { return "context_bar" }

func (s *ContextBarSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.ContextWindow == nil || stdin.ContextWindow.UsedPercentage == nil {
		return nil
	}
	return &SegmentOutput{Primary: render.ProgressBar(*stdin.ContextWindow.UsedPercentage, 10)}
}
