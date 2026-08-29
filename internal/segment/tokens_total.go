package segment

// TokensTotalSegment displays the cumulative total token count (all usage fields).
type TokensTotalSegment struct{}

func (s *TokensTotalSegment) Name() string { return "tokens_total" }

func (s *TokensTotalSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil {
		return nil
	}
	us := td.UsageStats
	total := us.InputTokens + us.OutputTokens + us.CacheCreationInputTokens + us.CacheReadInputTokens
	return &SegmentOutput{Primary: formatTokens(total)}
}
