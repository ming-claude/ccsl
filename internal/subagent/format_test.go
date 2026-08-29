package subagent

import (
	"testing"
	"time"

	"github.com/ming-claude/ccsl/internal/render"
)

func TestFormatElapsed(t *testing.T) {
	tests := []struct {
		seconds int
		want    string
	}{
		{0, "0s"},
		{-30, "0s"}, // a clock that moved backwards is not worth a negative age
		{9, "9s"},
		{59, "59s"},
		{60, "1m00s"},
		{185, "3m05s"},
		{3599, "59m59s"},
		{3600, "1h00m"},
		{3900, "1h05m"},
		{93600, "26h00m"},
	}
	for _, tc := range tests {
		got := formatElapsed(time.Duration(tc.seconds) * time.Second)
		if got != tc.want {
			t.Errorf("formatElapsed(%ds) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

func TestFormatTokens(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "0"},
		{500, "500"},
		{999, "999"},
		{1000, "1k"},
		{1234, "1.23k"},
		{12345, "12.3k"},
		{123456, "123k"},
		{1_000_000, "1M"},
		{8_444_000, "8.44M"},
	}
	for _, tc := range tests {
		if got := formatTokens(tc.n); got != tc.want {
			t.Errorf("formatTokens(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestPercent(t *testing.T) {
	tests := []struct {
		n, total, want int
	}{
		{0, 200000, 0},
		{68000, 200000, 34},
		{200000, 200000, 100},
		{220000, 200000, 110}, // an approximation past the window still reads
		{5, 0, 0},
		{-5, 100, 0},
	}
	for _, tc := range tests {
		if got := percent(tc.n, tc.total); got != tc.want {
			t.Errorf("percent(%d, %d) = %d, want %d", tc.n, tc.total, got, tc.want)
		}
	}
}

func TestSparkline(t *testing.T) {
	tests := []struct {
		name    string
		samples []int
		want    string
	}{
		{"none", nil, ""},
		{"one reading says nothing about movement", []int{4200}, ""},
		{"a stalled agent flatlines", []int{5000, 5000, 5000}, "▁▁▁"},
		{"a ramp", []int{0, 1000, 2000, 3000, 4000, 5000, 6000, 7000}, "▁▂▃▄▅▆▇█"},
		{"only the newest readings", []int{1, 2, 3, 0, 9, 9, 9, 9, 9, 0, 9}, "▁█████▁█"},
		{"a drop", []int{8000, 4000, 0}, "█▄▁"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sparkline(tc.samples)
			if got != tc.want {
				t.Errorf("sparkline(%v) = %q, want %q", tc.samples, got, tc.want)
			}
			if w := render.DisplayWidth(got); w > maxSparkSamples {
				t.Errorf("sparkline is %d columns, want at most %d", w, maxSparkSamples)
			}
		})
	}
}

func TestShortModel(t *testing.T) {
	tests := []struct {
		id   string
		want string
	}{
		{"", ""},
		{"claude-sonnet-4-5-20250929", "sonnet-4.5"},
		{"us.anthropic.claude-sonnet-4-5-20250929-v1:0", "sonnet-4.5"},
		{"claude-opus-4-5-latest", "opus-4.5"},
		{"claude-3-5-haiku-20241022", "3.5-haiku"},
		{"claude-haiku-4-5", "haiku-4.5"},
		{"claude-", ""},
		{"custom-model", "custom-model"},
		{"-4-5", "-4.5"}, // a payload string is never trusted to be well formed
	}
	for _, tc := range tests {
		if got := shortModel(tc.id); got != tc.want {
			t.Errorf("shortModel(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}
