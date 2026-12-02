package ratelimit

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
)

var now = time.Unix(1_800_000_000, 0)

func at(d time.Duration) int64 { return now.Add(d).Unix() }

func TestObserve(t *testing.T) {
	tests := []struct {
		name string
		prev Memory
		rl   *input.RateLimits
		want Memory
	}{
		{
			name: "records both windows",
			rl: &input.RateLimits{
				FiveHour: &input.RateLimit{ResetsAt: at(2 * time.Hour)},
				SevenDay: &input.RateLimit{ResetsAt: at(48 * time.Hour)},
			},
			want: Memory{FiveHour: at(2 * time.Hour), SevenDay: at(48 * time.Hour)},
		},
		{
			name: "expired window absent: kept so it reads as reset",
			prev: Memory{FiveHour: at(-10 * time.Minute), SevenDay: at(48 * time.Hour)},
			rl:   &input.RateLimits{SevenDay: &input.RateLimit{ResetsAt: at(48 * time.Hour)}},
			want: Memory{FiveHour: at(-10 * time.Minute), SevenDay: at(48 * time.Hour)},
		},
		{
			name: "window absent before its reset: forgotten (account lost it)",
			prev: Memory{FiveHour: at(2 * time.Hour), SevenDay: at(48 * time.Hour)},
			rl:   &input.RateLimits{SevenDay: &input.RateLimit{ResetsAt: at(48 * time.Hour)}},
			want: Memory{SevenDay: at(48 * time.Hour)},
		},
		{
			name: "no headers yet: untouched",
			prev: Memory{FiveHour: at(2 * time.Hour)},
			rl:   nil,
			want: Memory{FiveHour: at(2 * time.Hour)},
		},
		{
			name: "never seen stays unseen",
			rl:   &input.RateLimits{SevenDay: &input.RateLimit{ResetsAt: at(48 * time.Hour)}},
			want: Memory{SevenDay: at(48 * time.Hour)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cache", FileName)
			if tt.prev != (Memory{}) {
				if err := save(path, tt.prev); err != nil {
					t.Fatal(err)
				}
			}
			if got := Observe(path, tt.rl, now); got != tt.want {
				t.Errorf("Observe() = %+v, want %+v", got, tt.want)
			}
			if got := load(path); got != tt.want && tt.rl != nil {
				t.Errorf("persisted %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestObserve_CorruptFileStartsFresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	rl := &input.RateLimits{FiveHour: &input.RateLimit{ResetsAt: at(time.Hour)}}
	if got := Observe(path, rl, now); got.FiveHour != at(time.Hour) {
		t.Errorf("Observe() = %+v", got)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != FileName {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("directory holds %v, want only %s: a staging file was left behind", names, FileName)
	}
}

func TestJustReset(t *testing.T) {
	tests := []struct {
		name     string
		resetsAt int64
		want     bool
	}{
		{"never seen", 0, false},
		{"still running", at(time.Minute), false},
		{"reset moments ago", at(-time.Minute), true},
		{"reset at exactly now", at(0), true},
		{"reset longer than a window ago", at(-6 * time.Hour), false},
	}
	for _, tt := range tests {
		if got := JustReset(tt.resetsAt, FiveHourLength, now); got != tt.want {
			t.Errorf("%s: JustReset() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
