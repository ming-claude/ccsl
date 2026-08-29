package subagent

import (
	"strconv"
	"strings"
	"time"
)

// sparkRunes are the eighth-height blocks the token sparkline is drawn from.
var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// maxSparkSamples caps the sparkline well under the 16 readings the host
// keeps: a row's width is worth more to the label than to older history.
const maxSparkSamples = 8

// formatElapsed renders an agent's age compactly, widening the unit rather
// than the field: 42s, 3m05s, 1h04m.
func formatElapsed(d time.Duration) string {
	secs := int(d / time.Second)
	if secs < 0 {
		secs = 0
	}
	if secs < 60 {
		return strconv.Itoa(secs) + "s"
	}
	mins := secs / 60
	secs %= 60
	if mins < 60 {
		return strconv.Itoa(mins) + "m" + pad2(secs) + "s"
	}
	hours := mins / 60
	mins %= 60
	return strconv.Itoa(hours) + "h" + pad2(mins) + "m"
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// formatTokens renders a token count with adaptive units and three
// significant digits — 8.44M, 12.3k, 1k, 500 — matching the status line's
// token segments.
func formatTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return sig3(float64(n)/1_000_000) + "M"
	case n >= 1000:
		return sig3(float64(n)/1000) + "k"
	default:
		return strconv.Itoa(n)
	}
}

func sig3(v float64) string {
	var s string
	switch {
	case v >= 100:
		return strconv.FormatFloat(v, 'f', 0, 64)
	case v >= 10:
		s = strconv.FormatFloat(v, 'f', 1, 64)
	default:
		s = strconv.FormatFloat(v, 'f', 2, 64)
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

// percent returns n as a percentage of total, floored at zero. It is not
// capped at 100: the token count is an approximation of context occupancy and
// a reading past the window is worth seeing rather than hiding.
func percent(n, total int) int {
	if total <= 0 || n <= 0 {
		return 0
	}
	return n * 100 / total
}

// sparkline draws the token readings as blocks scaled between the window's
// own low and high, which is what makes a stalled agent (a flat row of low
// blocks) distinguishable from a producing one (a rising ramp). A single
// reading says nothing about movement and draws nothing.
func sparkline(samples []int) string {
	if len(samples) < 2 {
		return ""
	}
	if len(samples) > maxSparkSamples {
		samples = samples[len(samples)-maxSparkSamples:]
	}
	lo, hi := samples[0], samples[0]
	for _, v := range samples {
		lo = min(lo, v)
		hi = max(hi, v)
	}
	var b strings.Builder
	for _, v := range samples {
		level := 0
		if hi > lo {
			level = (v - lo) * (len(sparkRunes) - 1) / (hi - lo)
		}
		b.WriteRune(sparkRunes[level])
	}
	return b.String()
}

// shortModel reduces a model id to the part a reader recognises:
// "us.anthropic.claude-sonnet-4-5-20250929-v1:0" becomes "sonnet-4.5". The
// vendor prefix, the release date and the deployment version carry no
// information the row has room for.
func shortModel(id string) string {
	s := id
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndexByte(s, '.'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimPrefix(s, "claude-")
	if s == "" {
		return ""
	}

	parts := strings.Split(s, "-")
	for len(parts) > 1 && isTrailingNoise(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}

	out := parts[0]
	for _, p := range parts[1:] {
		if isNumeric(p) && out != "" && isNumeric(out[len(out)-1:]) {
			out += "." + p
			continue
		}
		out += "-" + p
	}
	return out
}

// isTrailingNoise reports whether a model id's last token is a release date
// (20250929), a deployment version (v1) or a floating alias (latest).
func isTrailingNoise(s string) bool {
	if s == "latest" {
		return true
	}
	if len(s) == 8 && isNumeric(s) {
		return true
	}
	return len(s) > 1 && s[0] == 'v' && isNumeric(s[1:])
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
