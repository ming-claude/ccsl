package segment

// FastModeSegment marks the session as running in fast mode. Not fast is the
// normal state, so only the exception is worth a cell.
type FastModeSegment struct{}

func (s *FastModeSegment) Name() string { return "fast_mode" }

func (s *FastModeSegment) Render(ctx *RenderContext) *SegmentOutput {
	on, known := ctx.Stdin.FastModeOn()
	if !known || !on {
		return nil
	}
	return &SegmentOutput{Primary: "fast"}
}
