package segment

// TokensOutputSegment displays the cumulative output token count.
type TokensOutputSegment struct{}

func (s *TokensOutputSegment) Name() string { return "tokens_output" }

func (s *TokensOutputSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil {
		return nil
	}
	return &SegmentOutput{
		Primary: formatTokens(td.UsageStats.OutputTokens),
	}
}
