package segment

// FastModeSegment owns the "model.fast_mode" switch. The tag normally rides
// inside the model name's parentheses ("Opus 4.7 (1M | fast)"), which
// ModelSegment renders; this child stands alone only when the model child is
// hidden or has no name to attach to, so switching the name off does not lose
// the mode. Not fast is the normal state, so only the exception is shown.
type FastModeSegment struct{}

func (s *FastModeSegment) Name() string { return "fast_mode" }

func (s *FastModeSegment) Render(ctx *RenderContext) *SegmentOutput {
	on, known := ctx.Stdin.FastModeOn()
	if !known || !on {
		return nil
	}
	if ctx.Stdin.Model != nil && !ctx.IsDisabled("model", "model") {
		return nil // folded into the model name
	}
	return &SegmentOutput{Primary: "fast"}
}
