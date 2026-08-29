package segment

// MemoryUsageSegment displays the system memory usage percentage.
// The value is pre-fetched from vm_stat during the concurrent fetch
// phase and stored in RenderContext.MemoryPct.
type MemoryUsageSegment struct{}

func (s *MemoryUsageSegment) Name() string { return "memory_usage" }

func (s *MemoryUsageSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.MemoryPct == "" {
		return nil
	}
	return &SegmentOutput{Primary: ctx.MemoryPct}
}
