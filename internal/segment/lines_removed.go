package segment

import (
	"fmt"
)

// LinesRemovedSegment displays the total lines removed in the session.
type LinesRemovedSegment struct{}

func (s *LinesRemovedSegment) Name() string { return "lines_removed" }

func (s *LinesRemovedSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("%d", stdin.Cost.TotalLinesRemoved)}
}
