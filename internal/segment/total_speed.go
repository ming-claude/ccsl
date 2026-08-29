package segment

// TotalSpeedSegment displays the session-average combined (input+output) token throughput.
type TotalSpeedSegment struct{}

func (s *TotalSpeedSegment) Name() string { return "total_speed" }

func (s *TotalSpeedSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil || stdin.ContextWindow == nil {
		return nil
	}
	if stdin.Cost.TotalAPIDurationMs == 0 {
		return nil
	}
	tokens := float64(stdin.ContextWindow.TotalInputTokens + stdin.ContextWindow.TotalOutputTokens)
	seconds := float64(stdin.Cost.TotalAPIDurationMs) / 1000.0
	speed := tokens / seconds
	return &SegmentOutput{Primary: formatSpeed(speed)}
}
