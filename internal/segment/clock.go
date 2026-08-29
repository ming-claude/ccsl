package segment

import "time"

// ClockSegment displays the current time (HH:MM:SS) when the statusline is rendered.
type ClockSegment struct{}

func (s *ClockSegment) Name() string { return "clock" }

func (s *ClockSegment) Render(_ *RenderContext) *SegmentOutput {
	return &SegmentOutput{Primary: time.Now().Format("15:04:05")}
}
