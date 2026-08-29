package segment

// ThinkingSegment marks extended thinking as switched off. Thinking is on by
// default, so the exception is the only state worth a cell.
type ThinkingSegment struct{}

func (s *ThinkingSegment) Name() string { return "thinking" }

func (s *ThinkingSegment) Render(ctx *RenderContext) *SegmentOutput {
	on, known := ctx.Stdin.ThinkingOn()
	if !known || on {
		return nil
	}
	return &SegmentOutput{Primary: "think off"}
}
