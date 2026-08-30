package segment

// ContextLengthSegment displays context occupancy as "Xk/Yk" (current/window).
type ContextLengthSegment struct{}

func (s *ContextLengthSegment) Name() string { return "context_length" }

func (s *ContextLengthSegment) Render(ctx *RenderContext) *SegmentOutput {
	used, size, ok := contextUsage(ctx)
	if !ok {
		return nil
	}
	return &SegmentOutput{Primary: formatTokens(used) + "/" + formatTokens(size)}
}
