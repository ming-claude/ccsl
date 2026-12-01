package segment

import "strings"

// CacheGroup composes the prompt-cache segments: cache_ttl and cache_hit,
// e.g. "52m 72% hit" or "cold ↻50k 72% hit".
type CacheGroup struct{}

func (g *CacheGroup) Name() string         { return "cache" }
func (g *CacheGroup) DefaultTitle() string { return "" }
func (g *CacheGroup) DefaultIcon(m StyleMode) string {
	return resolveIcon("cache", m)
}
func (g *CacheGroup) DefaultPriority() int { return 5 }

func (g *CacheGroup) Render(ctx *RenderContext) (*SegmentOutput, error) {
	var parts []string

	if !ctx.IsDisabled("cache", "ttl") {
		if out, _ := (&CacheTTLSegment{}).Render(ctx); out != nil {
			parts = append(parts, out.Primary)
		}
	}

	if !ctx.IsDisabled("cache", "hit") {
		if out, _ := (&CacheHitSegment{}).Render(ctx); out != nil {
			parts = append(parts, out.Primary)
		}
	}

	if len(parts) == 0 {
		return nil, nil
	}
	return &SegmentOutput{Primary: strings.Join(parts, " ")}, nil
}
