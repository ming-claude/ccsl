package segment

// defaultCompactReserveTokens is how much of the context window auto-compaction
// keeps in hand for the summary it writes. Claude Code does not publish the
// figure; this is the community's measured approximation.
const defaultCompactReserveTokens = 33_000

// CompactHeadroomSegment shows how many tokens are left before auto-compaction
// fires. A percentage of the raw window stops meaning anything near the end,
// because compaction happens well before the window is full.
type CompactHeadroomSegment struct {
	// ReserveTokens overrides defaultCompactReserveTokens. Zero means the
	// default; this is the seam a config knob attaches to.
	ReserveTokens int
}

func (s *CompactHeadroomSegment) Name() string { return "compact_headroom" }

func (s *CompactHeadroomSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil || ctx.Stdin.ContextWindow == nil {
		return nil
	}
	cw := ctx.Stdin.ContextWindow
	used, ok := cw.InputTokens()
	// Compaction fires relative to the effective window, which an
	// auto-compact window may hold below the model's.
	window := effectiveWindow(cw.ContextWindowSize, ctx.AutoCompact)
	if !ok || window <= 0 {
		return nil
	}

	reserve := s.ReserveTokens
	if reserve == 0 {
		reserve = defaultCompactReserveTokens
	}
	threshold := window - reserve
	if threshold <= 0 {
		// A reserve wider than the window leaves nothing to count down to.
		return nil
	}

	if headroom := threshold - used; headroom > 0 {
		return &SegmentOutput{Primary: formatTokens(headroom)}
	}
	return &SegmentOutput{Primary: "over"}
}
