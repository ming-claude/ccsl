package segment

// ThinkingTokensSegment shows what the last turn spent on extended thinking.
type ThinkingTokensSegment struct{}

func (s *ThinkingTokensSegment) Name() string { return "thinking_tokens" }

func (s *ThinkingTokensSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Transcript == nil || ctx.Transcript.LastTurn.ThinkingTokens <= 0 {
		return nil
	}
	return &SegmentOutput{Primary: formatTokens(ctx.Transcript.LastTurn.ThinkingTokens)}
}
