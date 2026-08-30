package segment

import "strconv"

// ContextPctSegment displays how much of the context window is in use.
type ContextPctSegment struct{}

func (s *ContextPctSegment) Name() string { return "context_pct" }

func (s *ContextPctSegment) Render(ctx *RenderContext) *SegmentOutput {
	pct, ok := contextPercent(ctx)
	if !ok {
		return nil
	}
	return &SegmentOutput{Primary: strconv.Itoa(pct) + "%"}
}
