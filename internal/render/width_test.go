package render

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want int
	}{
		{"ascii", "hello", 5},
		{"CJK", "你好", 4},
		{"mixed", "hi你好", 6},
		{"empty", "", 0},
		{"SGR", "\x1b[31mhello\x1b[0m", 5},
		{"CJK with SGR", "\x1b[32m你好\x1b[0m", 4},
		{"256 color", "\x1b[38;5;123mtest\x1b[0m", 4},
		{"truecolor block", "\x1b[48;2;1;2;3m\x1b[38;2;4;5;6m ok \x1b[0m", 4},
		{"combining mark", "é", 1},
		{"emoji ZWJ family", "👨‍👩‍👧", 2},
		// A regional-indicator pair is one cluster, counted once.
		{"regional indicator flag", "🇨🇳", 1},
		{"nerd font glyph", "\U000F02DA", 1},
		{"OSC 8 hyperlink", "\x1b]8;;https://github.com/o/r/pull/42\x1b\\PR #42\x1b]8;;\x1b\\", 6},
		{"OSC 8 BEL terminated", "\x1b]8;;https://x.io\x07label\x1b]8;;\x07", 5},
		{"OSC 0 window title", "\x1b]0;some title\x07text", 4},
		{"unterminated CSI", "abc\x1b[", 3},
		{"unterminated OSC", "abc\x1b]8;;https://x.io", 3},
		{"two-byte escape", "\x1bMabc", 3},
		{"nF charset select", "\x1b(Babc", 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DisplayWidth(tt.s); got != tt.want {
				t.Errorf("DisplayWidth(%q) = %d, want %d", tt.s, got, tt.want)
			}
		})
	}
}

// The width of a string must not depend on the environment. go-runewidth sets
// its default condition's EastAsianWidth from the locale, which under a CJK
// LANG would widen the box-drawing separator and the ellipsis to two columns
// each and make the budget shed segments that in fact fit.
func TestDisplayWidth_IgnoresEastAsianLocale(t *testing.T) {
	saved := runewidth.DefaultCondition.EastAsianWidth
	t.Cleanup(func() { runewidth.DefaultCondition.EastAsianWidth = saved })
	runewidth.DefaultCondition.EastAsianWidth = true

	ambiguous := map[string]int{" │ ": 3, "±": 1, "…": 1, "\U000F02DA": 1}
	for s, want := range ambiguous {
		if got := DisplayWidth(s); got != want {
			t.Errorf("DisplayWidth(%q) = %d under an East Asian locale, want %d", s, got, want)
		}
	}
}

func TestStripANSI(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want string
	}{
		{"colored text", "\x1b[31mhello\x1b[0m", "hello"},
		{"bold text", "\x1b[1mworld\x1b[0m", "world"},
		{"no ANSI", "plain", "plain"},
		{"empty", "", ""},
		{"multiple escapes", "\x1b[1m\x1b[31mhi\x1b[0m", "hi"},
		{"256 color", "\x1b[38;5;123mtest\x1b[0m", "test"},
		{"OSC 8 keeps only the label", "\x1b]8;;https://x.io/p\x1b\\PR #42\x1b]8;;\x1b\\", "PR #42"},
		{"OSC 8 BEL terminated", "\x1b]8;;https://x.io\x07label\x1b]8;;\x07", "label"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripANSI(tt.s); got != tt.want {
				t.Errorf("StripANSI(%q) = %q, want %q", tt.s, got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		maxWidth int
		want     string
	}{
		{"truncated", "hello world", 8, "hello w…"},
		{"fits exactly", "hello", 5, "hello"},
		{"shorter", "hi", 10, "hi"},
		{"CJK truncation", "你好世界", 5, "你好…"},
		{"CJK no split", "你好世界", 4, "你…"},
		{"empty string", "", 5, ""},
		{"zero width", "hello", 0, ""},
		{"width 1", "hello", 1, "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Truncate(tt.s, tt.maxWidth); got != tt.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", tt.s, tt.maxWidth, got, tt.want)
			}
		})
	}
}

// A cut with styling still open must close it, or the background colour bleeds
// across the rest of the terminal row and into the rows below.
func TestTruncate_ClosesOpenStyling(t *testing.T) {
	block := ColorizeBlock("hello world", "#282c34", "#c678dd")
	got := Truncate(block, 8)
	if !strings.HasSuffix(got, reset) {
		t.Errorf("truncated block does not end with a reset: %q", got)
	}
	if w := DisplayWidth(got); w != 8 {
		t.Errorf("DisplayWidth = %d, want 8: %q", w, got)
	}
	if text := StripANSI(got); text != " hello …" {
		t.Errorf("visible text = %q, want %q", text, " hello …")
	}
}

// A string that closed its own styling before the cut must not gain a reset.
func TestTruncate_NoResetWhenStyleClosed(t *testing.T) {
	got := Truncate("\x1b[31mred\x1b[0m plain tail", 9)
	want := "\x1b[31mred\x1b[0m plai…"
	if got != want {
		t.Errorf("Truncate = %q, want %q", got, want)
	}
}

// Cutting inside an OSC 8 hyperlink would leave the terminal swallowing every
// following character into the URL.
func TestTruncate_ClosesHyperlink(t *testing.T) {
	link := Hyperlink("PR #4242", "https://github.com/o/r/pull/4242")
	got := Truncate(link, 5)
	if w := DisplayWidth(got); w != 5 {
		t.Errorf("DisplayWidth = %d, want 5: %q", w, got)
	}
	if !strings.HasSuffix(got, linkClose+ellipsis) {
		t.Errorf("truncated hyperlink is not closed before the ellipsis: %q", got)
	}
	if strings.Count(got, linkOpen) != 2 {
		t.Errorf("expected one opener and one closer, got %q", got)
	}
}

// Truncation must never split an escape sequence, whatever column it lands on.
func TestTruncate_NeverSplitsEscapes(t *testing.T) {
	s := "\x1b[1m\x1b[38;5;123mabc\x1b]8;;https://example.com/a/b\x1b\\def\x1b]8;;\x1b\\ghi\x1b[0m"
	full := DisplayWidth(s)
	for w := 1; w <= full+2; w++ {
		got := Truncate(s, w)
		if gw := DisplayWidth(got); gw > w {
			t.Errorf("Truncate(_, %d) width %d exceeds the limit: %q", w, gw, got)
		}
		if strings.Contains(StripANSI(got), "example.com") {
			t.Errorf("Truncate(_, %d) leaked the URL as visible text: %q", w, got)
		}
		// An escape cut in half would leave a stray ESC with no sequence body.
		for i := 0; i < len(got); i++ {
			if got[i] == esc && escLen(got, i) < 2 {
				t.Errorf("Truncate(_, %d) left a bare ESC: %q", w, got)
			}
		}
	}
}

// Cutting must land on a grapheme boundary, never between a base character and
// its combining marks or inside an emoji ZWJ sequence.
func TestTruncate_GraphemeClusters(t *testing.T) {
	// "x" + a 2-column family emoji + "y" is 4 columns; 3 forces a cut where
	// the family sits.
	got := Truncate("x👨‍👩‍👧y", 3)
	if strings.ContainsRune(got, '\u200d') {
		t.Errorf("truncation split a ZWJ sequence: %q", got)
	}
	if w := DisplayWidth(got); w > 3 {
		t.Errorf("DisplayWidth = %d, want ≤ 3: %q", w, got)
	}
}

func TestEscLen(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want int
	}{
		{"CSI SGR", "\x1b[0m", 4},
		{"CSI with params", "\x1b[38;2;1;2;3m", 13},
		{"CSI cursor", "\x1b[2A", 4},
		{"OSC ST", "\x1b]8;;https://x\x1b\\", 16},
		{"OSC BEL", "\x1b]0;title\x07", 10},
		{"OSC unterminated", "\x1b]8;;https://x", 14},
		{"two-byte", "\x1bM", 2},
		{"nF", "\x1b(B", 3},
		{"lone ESC", "\x1b", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escLen(tt.s, 0); got != tt.want {
				t.Errorf("escLen(%q) = %d, want %d", tt.s, got, tt.want)
			}
		})
	}
}

func TestLinkURI(t *testing.T) {
	if uri, ok := linkURI("\x1b]8;;https://x.io\x1b\\"); !ok || uri != "https://x.io" {
		t.Errorf("linkURI open = (%q, %v)", uri, ok)
	}
	if uri, ok := linkURI(linkClose); !ok || uri != "" {
		t.Errorf("linkURI close = (%q, %v), want empty uri", uri, ok)
	}
	if _, ok := linkURI("\x1b[0m"); ok {
		t.Error("linkURI accepted an SGR sequence")
	}
	if _, ok := linkURI("\x1b]0;title\x07"); ok {
		t.Error("linkURI accepted a window-title OSC")
	}
}

func TestSGRKind(t *testing.T) {
	tests := []struct {
		seq    string
		sgr    bool
		clears bool
	}{
		{"\x1b[0m", true, true},
		{"\x1b[m", true, true},
		{"\x1b[0;0m", true, true},
		{"\x1b[31m", true, false},
		{"\x1b[48;2;1;2;3m", true, false},
		{"\x1b[2A", false, false},
		{"\x1b]8;;x\x1b\\", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.seq, func(t *testing.T) {
			sgr, clears := sgrKind(tt.seq)
			if sgr != tt.sgr || clears != tt.clears {
				t.Errorf("sgrKind(%q) = (%v, %v), want (%v, %v)", tt.seq, sgr, clears, tt.sgr, tt.clears)
			}
		})
	}
}
