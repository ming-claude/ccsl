package segment

import "time"

// CacheTTLSegment shows how long the prompt cache stays warm ("52m"), or, once
// it has gone cold, how many tokens the next request will have to re-cache
// ("cold ↻50k"). Claude Code re-runs the statusline when the cache expires, so
// the switch to cold shows up on time.
type CacheTTLSegment struct{}

func (s *CacheTTLSegment) Name() string { return "cache_ttl" }

func (s *CacheTTLSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil {
		return nil
	}
	pc := ctx.Stdin.PromptCache
	if pc == nil || !pc.CachingObserved {
		return nil
	}
	if pc.Warm && pc.ExpiresAt != nil {
		if remaining := time.Until(time.Unix(*pc.ExpiresAt, 0)); remaining > 0 {
			if remaining < time.Minute {
				return &SegmentOutput{Primary: "<1m"}
			}
			return &SegmentOutput{Primary: formatCountdown(remaining)}
		}
	}
	text := "cold"
	if n := pc.RecacheTokensIfCold; n != nil && *n > 0 {
		text += " ↻" + formatTokens(*n)
	}
	return &SegmentOutput{Primary: text}
}
