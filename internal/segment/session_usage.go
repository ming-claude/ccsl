package segment

import (
	"fmt"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/ratelimit"
	"github.com/ming-claude/ccsl/internal/render"
)

// SessionUsageSegment displays the 5-hour rate limit usage as a percentage
// and progress bar. Data is sourced from stdin rate_limits.
type SessionUsageSegment struct{}

func (s *SessionUsageSegment) Name() string                   { return "session_usage" }
func (s *SessionUsageSegment) DefaultTitle() string           { return "5h" }
func (s *SessionUsageSegment) DefaultIcon(_ StyleMode) string { return "" }
func (s *SessionUsageSegment) DefaultPriority() int           { return 10 }

func (s *SessionUsageSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	return renderUsagePeriod(ctx, usageWindow{
		pick:       func(rl *input.RateLimits) *input.RateLimit { return rl.FiveHour },
		remembered: func(m ratelimit.Memory) int64 { return m.FiveHour },
		length:     ratelimit.FiveHourLength,
		timerIcon:  "\U000F13AB", // nf-md-timer_sand (5h)
	})
}

// usageWindow describes one rate-limit window for renderUsagePeriod.
type usageWindow struct {
	pick       func(*input.RateLimits) *input.RateLimit
	remembered func(ratelimit.Memory) int64
	length     time.Duration
	timerIcon  string
}

// renderUsagePeriod is the shared logic for SessionUsageSegment and
// WeeklyUsageSegment. It extracts rate limit data from stdin.
//
// Claude Code builds rate_limits from the unified rate-limit response headers
// and omits what it cannot vouch for:
//   - rate_limits itself is absent until the first response carrying those
//     headers, always absent for API-key / Bedrock / Vertex sessions, and
//     absent once every window has expired;
//   - each window (five_hour, seven_day) is absent when the account has no such
//     window — Ultra plans carry no 5-hour limit, only seven_day — and also
//     once its resets_at has passed, until the next response opens a new one.
//
// The payload cannot tell those two apart, so ctx.RateLimitMemory does: a
// missing window remembered to have expired within one window length has
// reset and shows 0%; any other missing window is hidden. A missing
// rate_limits shows "loading..." only until the transcript proves a response
// has arrived.
func renderUsagePeriod(ctx *RenderContext, w usageWindow) (*SegmentOutput, error) {
	if ctx.Stdin == nil {
		return nil, nil
	}

	if ctx.Stdin.RateLimits == nil {
		if hasResponse(ctx) {
			return nil, nil // responses arrived without headers: no plan limits apply
		}
		return &SegmentOutput{Primary: "loading..."}, nil
	}

	rl := w.pick(ctx.Stdin.RateLimits)
	if rl == nil {
		if m := ctx.RateLimitMemory; m != nil && ratelimit.JustReset(w.remembered(*m), w.length, time.Now()) {
			// Reset and not reopened yet: the new window starts empty, and its
			// countdown begins with the next request.
			return &SegmentOutput{Primary: render.ProgressBar(0, 10) + " 0%"}, nil
		}
		return nil, nil // the account has no such window (Ultra: no 5h limit)
	}

	stale := isRateLimitOutdated(ctx, rl)

	pct := rl.UsedPercentage
	var primary string
	if stale {
		primary = fmt.Sprintf("%s \U000F02DA %.0f%%", render.ProgressBar(int(pct), 10), pct)
	} else {
		primary = fmt.Sprintf("%s %.0f%%", render.ProgressBar(int(pct), 10), pct)
	}
	if rl.ResetsAt > 0 {
		if remaining := time.Until(time.Unix(rl.ResetsAt, 0)); remaining > 0 {
			primary += " " + w.timerIcon + " " + formatCountdown(remaining)
		}
	}

	return &SegmentOutput{Primary: primary}, nil
}

// hasResponse reports whether the transcript records at least one API
// response, i.e. Claude Code has had a chance to observe rate-limit headers.
func hasResponse(ctx *RenderContext) bool {
	return ctx.Transcript != nil && !ctx.Transcript.LastResponseTime.IsZero()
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
	if !hasResponse(ctx) {
		return false
	}

	return time.Since(ctx.Transcript.LastResponseTime) > rateLimitStaleThreshold
}
