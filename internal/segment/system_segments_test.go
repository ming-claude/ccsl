package segment

import (
	"testing"
)

func TestTerminalWidth(t *testing.T) {
	seg := &TerminalWidthSegment{}

	if out := seg.Render(&RenderContext{TermWidth: 120}); out == nil || out.Primary != "120" {
		t.Errorf("got %+v, want Primary %q", out, "120")
	}
	// Unknown width: the renderer never probed one, so there is nothing to report.
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("expected nil output for unknown width, got %+v", out)
	}
}

func TestMemoryUsage(t *testing.T) {
	seg := &MemoryUsageSegment{}

	if out := seg.Render(&RenderContext{MemoryPct: "42%"}); out == nil || out.Primary != "42%" {
		t.Errorf("got %+v, want Primary %q", out, "42%")
	}
	if out := seg.Render(&RenderContext{}); out != nil {
		t.Errorf("expected nil output without a reading, got %+v", out)
	}
}
