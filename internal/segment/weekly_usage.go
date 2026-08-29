package segment

// WeeklyUsageSegment displays the 7-day rate limit usage as a percentage
// and progress bar. Data is sourced from stdin rate_limits.
type WeeklyUsageSegment struct{}

func (s *WeeklyUsageSegment) Name() string { return "weekly_usage" }

func (s *WeeklyUsageSegment) Render(ctx *RenderContext) *SegmentOutput {
	return renderUsagePeriod(ctx, sevenDayLimit, "\U000F1AE2") // nf-md-timer_sand_complete (7d)
}
