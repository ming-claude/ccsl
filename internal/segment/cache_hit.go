package segment

import "fmt"

// CacheHitSegment shows the session's prompt-cache hit ratio
// (cache_read / all input tokens) as "72% hit".
type CacheHitSegment struct{}

func (s *CacheHitSegment) Name() string { return "cache_hit" }

func (s *CacheHitSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil {
		return nil
	}
	pc := ctx.Stdin.PromptCache
	if pc == nil || !pc.CachingObserved || pc.HitRatio == nil {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("%.0f%% hit", *pc.HitRatio*100)}
}
