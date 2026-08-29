package segment

// ContextLengthSegment displays context occupancy as "Xk/Yk" (current/window).
type ContextLengthSegment struct{}

func (s *ContextLengthSegment) Name() string { return "context_length" }

func (s *ContextLengthSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.ContextWindow == nil {
		return nil
	}
	cw := stdin.ContextWindow
	// current_usage is null until the first API response and again after
	// /compact. The session-wide total_* counters are not a substitute: they
	// only grow and are unrelated to how full the window is.
	current, ok := cw.InputTokens()
	if !ok || cw.ContextWindowSize <= 0 {
		return nil
	}
	return &SegmentOutput{
		Primary: formatTokens(current) + "/" + formatTokens(cw.ContextWindowSize),
	}
}
