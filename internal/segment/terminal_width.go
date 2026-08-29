package segment

import (
	"strconv"
)

// TerminalWidthSegment displays the width the renderer is laying out against.
type TerminalWidthSegment struct{}

func (s *TerminalWidthSegment) Name() string { return "terminal_width" }

func (s *TerminalWidthSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.TermWidth <= 0 {
		return nil
	}
	return &SegmentOutput{Primary: strconv.Itoa(ctx.TermWidth)}
}
