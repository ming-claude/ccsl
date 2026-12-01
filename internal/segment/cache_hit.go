package segment

import "fmt"

// CacheHitSegment shows the session's prompt-cache hit ratio
// (cache_read / all input tokens) as "72% hit".
type CacheHitSegment struct{}

func (s *CacheHitSegment) Name() string         { return "cache_hit" }
func (s *CacheHitSegment) DefaultTitle() string { return "" }
func (s *CacheHitSegment) DefaultIcon(m StyleMode) string {
	return resolveIcon("cache_hit", m)
}
func (s *CacheHitSegment) DefaultPriority() int { return 4 }

func (s *CacheHitSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	if ctx.Stdin == nil {
		return nil, nil
	}
	pc := ctx.Stdin.PromptCache
	if pc == nil || !pc.CachingObserved || pc.HitRatio == nil {
		return nil, nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("%.0f%% hit", *pc.HitRatio*100)}, nil
}
