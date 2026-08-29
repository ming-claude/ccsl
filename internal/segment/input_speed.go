package segment

// InputSpeedSegment displays the session-average input token throughput.
type InputSpeedSegment struct{}

func (s *InputSpeedSegment) Name() string { return "input_speed" }

func (s *InputSpeedSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil || stdin.ContextWindow == nil {
		return nil
	}
	if stdin.Cost.TotalAPIDurationMs == 0 {
		return nil
	}
	tokens := float64(stdin.ContextWindow.TotalInputTokens)
	seconds := float64(stdin.Cost.TotalAPIDurationMs) / 1000.0
	speed := tokens / seconds
	return &SegmentOutput{Primary: formatSpeed(speed)}
}
