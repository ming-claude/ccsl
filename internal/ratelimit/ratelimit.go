// Package ratelimit remembers which rate-limit windows an account has.
//
// Claude Code drops a window from the statusline payload once its resets_at
// passes and only brings it back with the next response's headers. In that
// gap a Max account's payload (seven_day only) is indistinguishable from an
// Ultra account's, which has no five-hour window at all. Remembering each
// window's last resets_at across runs tells the two apart: a remembered window
// that just expired has reset to zero; one never seen does not exist.
package ratelimit

import (
	"os"
	"path/filepath"
	"time"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/input"
)

// FileName is the memory file inside ccsl's cache directory.
const FileName = "rate_limits.json"

// Window lengths bound how long an expired window is still reported as
// freshly reset: past one full length, the memory is too old to vouch for.
const (
	FiveHourLength = 5 * time.Hour
	SevenDayLength = 7 * 24 * time.Hour
)

// Memory holds the resets_at (unix seconds) last seen per window; 0 means
// the window has not been seen.
type Memory struct {
	FiveHour int64 `json:"five_hour,omitempty"`
	SevenDay int64 `json:"seven_day,omitempty"`
}

// JustReset reports whether a window remembered at resetsAt expired within
// the last length, i.e. it exists for this account and currently stands
// at zero until the next response opens a new one.
func JustReset(resetsAt int64, length time.Duration, now time.Time) bool {
	if resetsAt <= 0 {
		return false
	}
	reset := time.Unix(resetsAt, 0)
	return !now.Before(reset) && now.Before(reset.Add(length))
}

// Observe folds the payload's rate limits into the memory stored at path and
// returns the result. A present window records its resets_at. An absent
// window whose remembered reset is still ahead cannot have expired, so the
// account no longer has it (e.g. switched to Ultra) and it is forgotten. A nil
// rl (no headers seen yet) leaves the memory untouched. The file is rewritten
// only when the memory changes; I/O errors degrade to an in-memory result.
func Observe(path string, rl *input.RateLimits, now time.Time) Memory {
	prev := load(path)
	if rl == nil {
		return prev
	}
	next := Memory{
		FiveHour: fold(prev.FiveHour, rl.FiveHour, now),
		SevenDay: fold(prev.SevenDay, rl.SevenDay, now),
	}
	if next != prev {
		_ = save(path, next)
	}
	return next
}

func fold(prev int64, w *input.RateLimit, now time.Time) int64 {
	switch {
	case w != nil && w.ResetsAt > 0:
		return w.ResetsAt
	case w != nil:
		return prev // present without a reset time: nothing new to learn
	case prev > now.Unix():
		return 0 // absent before its reset: the account has no such window
	default:
		return prev
	}
}

func load(path string) Memory {
	var m Memory
	data, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	if err := gojson.Unmarshal(data, &m); err != nil {
		return Memory{}
	}
	return m
}

// save writes through a unique temp file and rename, so concurrent
// statusline runs from several sessions never interleave partial writes.
func save(path string, m Memory) error {
	data, err := gojson.Marshal(m)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, FileName+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
