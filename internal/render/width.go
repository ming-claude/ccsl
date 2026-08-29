package render

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

const (
	esc      = '\x1b'
	bel      = '\x07'
	st       = "\x1b\\"
	ellipsis = "…"
)

// widthCond pins the width tables instead of using go-runewidth's default
// condition, which reads EastAsianWidth from the environment: under a CJK
// LANG every Nerd Font glyph and box-drawing separator would measure two
// columns and the budget would shed segments that in fact fit. Width must be
// a function of the string alone. StringWidth walks grapheme clusters, so
// combining marks and emoji ZWJ sequences count once.
var widthCond = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// escLen returns the byte length of the escape sequence starting at s[i],
// which must be ESC. It recognises CSI (ESC [, parameter and intermediate
// bytes, one final byte 0x40-0x7e), the string sequences OSC/DCS/SOS/PM/APC
// (ESC ] P X ^ _, terminated by BEL or ST), nF sequences (ESC, intermediate
// bytes, one final byte) and plain two-byte escapes. An unterminated sequence
// runs to the end of s.
func escLen(s string, i int) int {
	j := i + 1
	if j >= len(s) {
		return 1
	}
	switch c := s[j]; {
	case c == '[':
		for j++; j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f; j++ {
		}
		if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
			j++
		}
	case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
		for j++; j < len(s); j++ {
			if s[j] == bel {
				return j + 1 - i
			}
			if s[j] == esc {
				if j+1 < len(s) && s[j+1] == '\\' {
					return j + 2 - i
				}
				return j - i
			}
		}
	case c >= 0x20 && c <= 0x2f:
		for j++; j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f; j++ {
		}
		if j < len(s) {
			j++
		}
	default:
		j++
	}
	return j - i
}

// sgrKind reports whether seq is an SGR sequence and, if so, whether it clears
// every attribute (CSI m with no parameters or only zeros).
func sgrKind(seq string) (sgr, clears bool) {
	if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return false, false
	}
	for _, b := range []byte(seq[2 : len(seq)-1]) {
		if b != '0' && b != ';' {
			return true, false
		}
	}
	return true, true
}

// linkURI returns the target of an OSC 8 hyperlink sequence. An empty target
// closes the hyperlink opened by an earlier sequence.
func linkURI(seq string) (uri string, isLink bool) {
	const prefix = "\x1b]8;"
	if !strings.HasPrefix(seq, prefix) {
		return "", false
	}
	body := strings.TrimSuffix(strings.TrimSuffix(seq[len(prefix):], st), string(bel))
	_, uri, ok := strings.Cut(body, ";")
	if !ok {
		return "", false
	}
	return uri, true
}

// DisplayWidth returns the number of terminal columns s occupies. Escape
// sequences — including the URI inside an OSC 8 hyperlink — count as zero.
func DisplayWidth(s string) int {
	width := 0
	for i := 0; i < len(s); {
		if s[i] == esc {
			i += escLen(s, i)
			continue
		}
		j := i
		for j < len(s) && s[j] != esc {
			j++
		}
		width += widthCond.StringWidth(s[i:j])
		i = j
	}
	return width
}

// Truncate cuts s to maxWidth display columns, reserving the last column for
// "…" when it has to cut. Escape sequences are copied through whole, so a cut
// can never land inside one: text is cut on a grapheme-cluster boundary, an
// open OSC 8 hyperlink is closed before the ellipsis, and open styling is
// reset after it so a background colour cannot bleed past the cut.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if DisplayWidth(s) <= maxWidth {
		return s
	}

	limit := maxWidth - 1
	var b strings.Builder
	width := 0
	styled := false
	linked := false

	for i := 0; i < len(s); {
		if s[i] == esc {
			n := escLen(s, i)
			seq := s[i : i+n]
			b.WriteString(seq)
			if sgr, clears := sgrKind(seq); sgr {
				styled = !clears
			} else if uri, ok := linkURI(seq); ok {
				linked = uri != ""
			}
			i += n
			continue
		}

		j := i
		for j < len(s) && s[j] != esc {
			j++
		}
		run := s[i:j]
		if w := DisplayWidth(run); width+w <= limit {
			b.WriteString(run)
			width += w
			i = j
			continue
		}
		b.WriteString(widthCond.Truncate(run, limit-width, ""))
		break
	}

	if linked {
		b.WriteString(linkClose)
	}
	b.WriteString(ellipsis)
	if styled {
		b.WriteString(reset)
	}
	return b.String()
}

// StripANSI removes every escape sequence from s, leaving the visible text.
func StripANSI(s string) string {
	if !strings.ContainsRune(s, esc) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == esc {
			i += escLen(s, i)
			continue
		}
		j := i
		for j < len(s) && s[j] != esc {
			j++
		}
		b.WriteString(s[i:j])
		i = j
	}
	return b.String()
}
