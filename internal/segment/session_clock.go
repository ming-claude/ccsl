package segment

import (
	"fmt"
)

// SessionClockSegment displays session duration formatted as "Xh Xm", "Xm Xs", or "Xs".
type SessionClockSegment struct{}

func (s *SessionClockSegment) Name() string { return "session_clock" }

func (s *SessionClockSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Cost == nil {
		return nil
	}
	ms := stdin.Cost.TotalDurationMs
	if ms <= 0 {
		return nil
	}
	return &SegmentOutput{Primary: formatDuration(ms)}
}

func formatDuration(ms int64) string {
	totalSec := ms / 1000
	hours := totalSec / 3600
	minutes := (totalSec % 3600) / 60
	seconds := totalSec % 60

	if hours > 0 {
		return fmt.Sprintf("%dh%dm", hours, minutes)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm%ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}
