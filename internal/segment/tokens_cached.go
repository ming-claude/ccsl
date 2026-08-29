package segment

// TokensCachedSegment displays the cumulative cached token count
// (cache creation + cache read input tokens).
type TokensCachedSegment struct{}

func (s *TokensCachedSegment) Name() string { return "tokens_cached" }

func (s *TokensCachedSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil {
		return nil
	}
	total := td.UsageStats.CacheCreationInputTokens + td.UsageStats.CacheReadInputTokens
	return &SegmentOutput{Primary: formatTokens(total)}
}
