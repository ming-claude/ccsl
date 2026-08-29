package segment

import (
	"fmt"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
)

const (
	fiveHourWindow = 5 * time.Hour
	sevenDayWindow = 7 * 24 * time.Hour

	// projectionMinElapsed is how much of the window must have passed before a
	// linear extrapolation says anything. A minute into a five-hour window,
	// one busy turn projects to the cap.
	projectionMinElapsed = 0.05

	// projectionMinDelta is how far above the current figure the projection
	// must land to be worth the width, in percentage points.
	projectionMinDelta = 5.0
)

// RateLimitProjectionSegment extrapolates a rate-limit window's usage to the
// moment it closes, assuming the current burn rate holds. The zero value
// projects the five-hour window.
type RateLimitProjectionSegment struct {
	// Weekly selects the seven-day window instead of the five-hour one.
	Weekly bool
}

func (s *RateLimitProjectionSegment) Name() string { return "limit_projection" }

func (s *RateLimitProjectionSegment) Render(ctx *RenderContext) *SegmentOutput {
	pick, window := fiveHourLimit, fiveHourWindow
	if s.Weekly {
		pick, window = sevenDayLimit, sevenDayWindow
	}

	rl := rateLimitFor(ctx, pick)
	if rl == nil || rl.ResetsAt <= 0 {
		return nil
	}

	projected, ok := projectRateLimit(rl, window, time.Now())
	if !ok || projected < rl.UsedPercentage+projectionMinDelta {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("→%.0f%%", projected)}
}

// projectRateLimit returns the used percentage the window is heading for.
// resets_at is a UNIX second, and the window opened one window length before
// it. The projection is not reported when the elapsed sample is too small to
// extrapolate from, or when the window has already closed and the figure
// describes a period that is over.
func projectRateLimit(rl *input.RateLimit, window time.Duration, now time.Time) (float64, bool) {
	resets := time.Unix(rl.ResetsAt, 0)
	elapsed := now.Sub(resets.Add(-window))
	fraction := float64(elapsed) / float64(window)
	if fraction < projectionMinElapsed || fraction >= 1 {
		return 0, false
	}
	projected := rl.UsedPercentage / fraction
	if projected > 100 {
		projected = 100
	}
	return projected, true
}
