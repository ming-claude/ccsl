package segment

import (
	"fmt"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/render"
)

// SessionUsageSegment displays the 5-hour rate limit usage as a percentage
// and progress bar. Data is sourced from stdin rate_limits.
type SessionUsageSegment struct{}

func (s *SessionUsageSegment) Name() string { return "session_usage" }

func (s *SessionUsageSegment) Render(ctx *RenderContext) *SegmentOutput {
	return renderUsagePeriod(ctx, fiveHourLimit, "\U000F13AB") // nf-md-timer_sand (5h)
}

// fiveHourLimit and sevenDayLimit select one window out of the payload.
func fiveHourLimit(rl *input.RateLimits) *input.RateLimit { return rl.FiveHour }
func sevenDayLimit(rl *input.RateLimits) *input.RateLimit { return rl.SevenDay }

// renderUsagePeriod is the shared body of SessionUsageSegment and
// WeeklyUsageSegment.
func renderUsagePeriod(
	ctx *RenderContext,
	pick func(*input.RateLimits) *input.RateLimit,
	timerIcon string,
) *SegmentOutput {
	rl := rateLimitFor(ctx, pick)
	if rl == nil {
		return nil
	}

	pct := rl.UsedPercentage
	primary := render.ProgressBar(int(pct), 10)
	if isRateLimitOutdated(ctx, rl) {
		primary += " \U000F02DA" // nf-md-history
	}
	primary += fmt.Sprintf(" %.0f%%", pct)
	if rl.ResetsAt > 0 {
		if remaining := time.Until(time.Unix(rl.ResetsAt, 0)); remaining > 0 {
			primary += " " + timerIcon + " " + formatCountdown(remaining)
		}
	}

	return &SegmentOutput{Primary: primary}
}

// rateLimitFor returns the selected window, or nil when the payload carries no
// rate-limit data. The process is single-shot, so absent data will not arrive
// later in this run and the segment must simply not render.
func rateLimitFor(ctx *RenderContext, pick func(*input.RateLimits) *input.RateLimit) *input.RateLimit {
	if ctx.Stdin == nil || ctx.Stdin.RateLimits == nil {
		return nil
	}
	return pick(ctx.Stdin.RateLimits)
}

// rateLimitStaleThreshold is the maximum age of transcript data before
// rate-limit percentages are considered outdated.
const rateLimitStaleThreshold = 10 * time.Minute

// isRateLimitOutdated returns true when the rate-limit data should no
// longer be trusted. Two conditions trigger this:
//  1. The rate-limit window has already reset (resets_at in the past).
//  2. The last API response is older than rateLimitStaleThreshold,
//     meaning the underlying data snapshot is too old to be meaningful.
func isRateLimitOutdated(ctx *RenderContext, rl *input.RateLimit) bool {
	// Window already expired — data is from a previous period.
	if rl.ResetsAt > 0 && time.Now().After(time.Unix(rl.ResetsAt, 0)) {
		return true
	}

	// No transcript or no events — can't determine freshness, trust stdin.
	if ctx.Transcript == nil || ctx.Transcript.LastResponseTime.IsZero() {
		return false
	}

	return time.Since(ctx.Transcript.LastResponseTime) > rateLimitStaleThreshold
}
