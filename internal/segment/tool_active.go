package segment

import (
	"github.com/ming-claude/ccsl/internal/render"
)

// ToolActiveSegment displays the tool invocation that is running now.
type ToolActiveSegment struct{}

func (s *ToolActiveSegment) Name() string { return "tool_active" }

func (s *ToolActiveSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil || len(td.ActiveTools) == 0 {
		return nil
	}

	// ActiveTools is newest first.
	tool := td.ActiveTools[0]
	primary := tool.Name
	if tool.Context != "" {
		primary += ": " + tool.Context
	}
	// The context is a command or a path; the width budget shortens it on
	// rune boundaries rather than this segment cutting bytes.
	return &SegmentOutput{
		Primary:    primary,
		IsVariable: true,
		MinWidth:   render.DisplayWidth(tool.Name),
	}
}
