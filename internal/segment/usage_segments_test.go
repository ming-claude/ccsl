package segment

import (
	"strings"
	"testing"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/transcript"
)

func TestSessionUsage_FromStdin(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				FiveHour: &input.RateLimit{UsedPercentage: 42},
			},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// borderless bar (width=10), percentage.
	want := "████▏      42%"
	if out.Primary != want {
		t.Errorf("got %q, want %q", out.Primary, want)
	}
}

// The process is single-shot: absent rate-limit data will not arrive later in
// this run, so the segment must stand down rather than claim to be loading.
func TestUsage_MissingData(t *testing.T) {
	cases := []struct {
		name  string
		seg   Segment
		stdin *input.StdinData
	}{
		{"5h no rate_limits", &SessionUsageSegment{}, &input.StdinData{}},
		{"7d no rate_limits", &WeeklyUsageSegment{}, &input.StdinData{}},
		{"5h period absent", &SessionUsageSegment{}, &input.StdinData{RateLimits: &input.RateLimits{SevenDay: &input.RateLimit{}}}},
		{"7d period absent", &WeeklyUsageSegment{}, &input.StdinData{RateLimits: &input.RateLimits{FiveHour: &input.RateLimit{}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if out := tc.seg.Render(&RenderContext{Stdin: tc.stdin}); out != nil {
				t.Errorf("expected nil output, got %+v", out)
			}
		})
	}
}

func TestSessionUsage_Outdated(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				FiveHour: &input.RateLimit{
					UsedPercentage: 30,
					ResetsAt:       time.Now().Add(-1 * time.Hour).Unix(), // already reset
				},
			},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// Stale data: should contain history icon and percentage
	wantIcon := "\U000F02DA"
	if !strings.Contains(out.Primary, wantIcon) {
		t.Errorf("expected history icon in %q", out.Primary)
	}
	if !strings.Contains(out.Primary, "30%") {
		t.Errorf("expected percentage in %q", out.Primary)
	}
}

func TestWeeklyUsage_Outdated(t *testing.T) {
	seg := &WeeklyUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				SevenDay: &input.RateLimit{
					UsedPercentage: 38,
					ResetsAt:       time.Now().Add(-2 * time.Hour).Unix(),
				},
			},
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	wantIcon := "\U000F02DA"
	if !strings.Contains(out.Primary, wantIcon) {
		t.Errorf("expected history icon in %q", out.Primary)
	}
	if !strings.Contains(out.Primary, "38%") {
		t.Errorf("expected percentage in %q", out.Primary)
	}
}

func TestSessionUsage_OutdatedByTranscriptAge(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				FiveHour: &input.RateLimit{
					UsedPercentage: 1,
					ResetsAt:       time.Now().Add(1 * time.Hour).Unix(), // window NOT expired
				},
			},
		},
		Transcript: &transcript.TranscriptData{
			LastResponseTime: time.Now().Add(-15 * time.Minute), // 15 min ago > 10 min threshold
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	wantIcon := "\U000F02DA"
	if !strings.Contains(out.Primary, wantIcon) {
		t.Errorf("expected history icon in %q", out.Primary)
	}
	if !strings.Contains(out.Primary, "1%") {
		t.Errorf("expected percentage in %q", out.Primary)
	}
}

func TestSessionUsage_FreshTranscript(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				FiveHour: &input.RateLimit{
					UsedPercentage: 50,
					ResetsAt:       time.Now().Add(2 * time.Hour).Unix(),
				},
			},
		},
		Transcript: &transcript.TranscriptData{
			LastResponseTime: time.Now().Add(-3 * time.Minute), // 3 min ago < 10 min threshold
		},
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	// Should show normal percentage without history icon
	if strings.Contains(out.Primary, "\U000F02DA") {
		t.Error("expected no history icon for fresh data")
	}
}

func TestSessionUsage_NoTranscript_TrustsStdin(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{
		Stdin: &input.StdinData{
			RateLimits: &input.RateLimits{
				FiveHour: &input.RateLimit{
					UsedPercentage: 50,
					ResetsAt:       time.Now().Add(2 * time.Hour).Unix(),
				},
			},
		},
		// no Transcript — can't determine freshness
	}
	out := seg.Render(ctx)
	if out == nil {
		t.Fatal("expected non-nil output")
	}
	if strings.Contains(out.Primary, "\U000F02DA") {
		t.Error("expected no history icon without transcript")
	}
}

func TestSessionUsage_NilStdin(t *testing.T) {
	seg := &SessionUsageSegment{}
	ctx := &RenderContext{Stdin: nil}
	out := seg.Render(ctx)
	if out != nil {
		t.Fatalf("expected nil output, got %+v", out)
	}
}

// projectRateLimit is the arithmetic worth pinning: resets_at is a UNIX
// second and the window opened one window length before it.
func TestProjectRateLimit(t *testing.T) {
	now := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)

	// resetsIn builds a limit whose window closes d from now.
	resetsIn := func(pct float64, d time.Duration) *input.RateLimit {
		return &input.RateLimit{UsedPercentage: pct, ResetsAt: now.Add(d).Unix()}
	}

	tests := []struct {
		name   string
		rl     *input.RateLimit
		window time.Duration
		wantOK bool
		want   float64
	}{
		{
			// Half the 5h window gone, 40% burned -> 80% by close.
			name:   "half a five-hour window",
			rl:     resetsIn(40, 2*time.Hour+30*time.Minute),
			window: fiveHourWindow,
			wantOK: true,
			want:   80,
		},
		{
			// A fifth of the 7d window gone, 30% burned -> capped at 100%.
			name:   "seven-day window clamps at the cap",
			rl:     resetsIn(30, 5*24*time.Hour+14*time.Hour+24*time.Minute),
			window: sevenDayWindow,
			wantOK: true,
			want:   100,
		},
		{
			name:   "quarter of a five-hour window",
			rl:     resetsIn(10, 3*time.Hour+45*time.Minute),
			window: fiveHourWindow,
			wantOK: true,
			want:   40,
		},
		{
			// Too early for the burn rate to mean anything.
			name:   "barely into the window",
			rl:     resetsIn(2, 4*time.Hour+55*time.Minute),
			window: fiveHourWindow,
			wantOK: false,
		},
		{
			name:   "window already closed",
			rl:     resetsIn(90, -time.Minute),
			window: fiveHourWindow,
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := projectRateLimit(tt.rl, tt.window, now)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("got %.2f, want %.2f", got, tt.want)
			}
		})
	}
}

func TestRateLimitProjectionSegment(t *testing.T) {
	// Half the five-hour window gone with 40% burned projects to 80%.
	halfway := &input.RateLimit{UsedPercentage: 40, ResetsAt: time.Now().Add(2*time.Hour + 30*time.Minute).Unix()}
	ctx := &RenderContext{Stdin: &input.StdinData{RateLimits: &input.RateLimits{FiveHour: halfway}}}
	if out := (&RateLimitProjectionSegment{}).Render(ctx); out == nil || out.Primary != "→80%" {
		t.Errorf("got %+v, want Primary %q", out, "→80%")
	}

	// The weekly window is a different segment instance over the same payload.
	weekly := &input.RateLimit{UsedPercentage: 40, ResetsAt: time.Now().Add(3*24*time.Hour + 12*time.Hour).Unix()}
	ctx = &RenderContext{Stdin: &input.StdinData{RateLimits: &input.RateLimits{SevenDay: weekly}}}
	if out := (&RateLimitProjectionSegment{Weekly: true}).Render(ctx); out == nil || out.Primary != "→80%" {
		t.Errorf("weekly: got %+v, want Primary %q", out, "→80%")
	}
	// The five-hour instance sees no five-hour window in that payload.
	if out := (&RateLimitProjectionSegment{}).Render(ctx); out != nil {
		t.Errorf("wrong window: expected nil, got %+v", out)
	}

	// A burn rate that lands within a few points of where it already is says
	// nothing worth the width.
	steady := &input.RateLimit{UsedPercentage: 48, ResetsAt: time.Now().Add(15 * time.Minute).Unix()}
	ctx = &RenderContext{Stdin: &input.StdinData{RateLimits: &input.RateLimits{FiveHour: steady}}}
	if out := (&RateLimitProjectionSegment{}).Render(ctx); out != nil {
		t.Errorf("flat projection: expected nil, got %+v", out)
	}

	// Missing data of every shape.
	noReset := &input.RateLimit{UsedPercentage: 40}
	ctx = &RenderContext{Stdin: &input.StdinData{RateLimits: &input.RateLimits{FiveHour: noReset}}}
	if out := (&RateLimitProjectionSegment{}).Render(ctx); out != nil {
		t.Errorf("no resets_at: expected nil, got %+v", out)
	}
	if out := (&RateLimitProjectionSegment{}).Render(&RenderContext{Stdin: &input.StdinData{}}); out != nil {
		t.Errorf("no rate_limits: expected nil, got %+v", out)
	}
	if out := (&RateLimitProjectionSegment{}).Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: expected nil, got %+v", out)
	}
}
