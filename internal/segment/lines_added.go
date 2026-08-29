package segment

import (
	"fmt"
)

// LinesAddedSegment displays the total lines added in the session.
type LinesAddedSegment struct{}

func (s *LinesAddedSegment) Name() string { return "lines_added" }

func (s *LinesAddedSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("%d", stdin.Cost.TotalLinesAdded)}
}
