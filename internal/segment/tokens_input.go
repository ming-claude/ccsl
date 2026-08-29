package segment

// TokensInputSegment displays the cumulative input token count.
type TokensInputSegment struct{}

func (s *TokensInputSegment) Name() string { return "tokens_input" }

func (s *TokensInputSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil {
		return nil
	}
	return &SegmentOutput{
		Primary: formatTokens(td.UsageStats.InputTokens),
	}
}
