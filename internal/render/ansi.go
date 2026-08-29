// Package render turns segment output into the ANSI status line Claude Code
// prints under its prompt.
//
// Claude Code does not pass our bytes through: it parses them and re-renders
// the result with its own cell grid. Only SGR colours, bold/dim/italic/
// underline/strikethrough/inverse and OSC 8 hyperlinks survive; cursor
// movement, erases, blink and every other escape are dropped. It also trims
// each line, so leading whitespace is lost and a blank line disappears
// entirely rather than reserving a row.
package render

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	reset     = "\x1b[0m"
	linkOpen  = "\x1b]8;;"
	linkClose = "\x1b]8;;" + st
)

// namedColors maps color names to their ANSI escape codes.
var namedColors = map[string]string{
	"red":     "\x1b[31m",
	"green":   "\x1b[32m",
	"yellow":  "\x1b[33m",
	"blue":    "\x1b[34m",
	"magenta": "\x1b[35m",
	"cyan":    "\x1b[36m",
	"white":   "\x1b[37m",
	"dim":     "\x1b[2m",
}

// colorCode returns the ANSI escape code for a color string.
// Supports named colors, hex colors (#rrggbb), and 256-color codes.
// isBg selects background (48) vs foreground (38) mode.
// Returns "" if the color is empty or invalid.
func colorCode(color string, isBg bool) string {
	if color == "" {
		return ""
	}

	base := 38
	if isBg {
		base = 48
	}

	switch {
	case namedColors[color] != "":
		if isBg {
			// Named colors: fg is 3x, bg is 4x.
			code := namedColors[color]
			return strings.Replace(code, "\x1b[3", "\x1b[4", 1)
		}
		return namedColors[color]
	case strings.HasPrefix(color, "#") && len(color) == 7:
		r, errR := strconv.ParseUint(color[1:3], 16, 8)
		g, errG := strconv.ParseUint(color[3:5], 16, 8)
		b, errB := strconv.ParseUint(color[5:7], 16, 8)
		if errR != nil || errG != nil || errB != nil {
			return ""
		}
		return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", base, r, g, b)
	default:
		n, err := strconv.Atoi(color)
		if err != nil || n < 0 || n > 255 {
			return ""
		}
		return fmt.Sprintf("\x1b[%d;5;%dm", base, n)
	}
}

// Colorize wraps text with ANSI foreground color codes. Supports named colors,
// hex colors (e.g. "#ff0000"), and 256-color codes (e.g. "123"). Empty text or
// color returns text unchanged.
func Colorize(text, color string) string {
	if text == "" || color == "" {
		return text
	}
	code := colorCode(color, false)
	if code == "" {
		return text
	}
	return code + text + reset
}

// ColorizeBlock wraps text with foreground and background colors, adding
// blockInset padding columns (one space on each side) for a block/badge
// appearance. When bg is empty or unrenderable, falls back to fg-only
// coloring via Colorize.
func ColorizeBlock(text, fg, bg string) string {
	if text == "" {
		return text
	}
	bgCode := colorCode(bg, true)
	if bgCode == "" {
		return Colorize(text, fg)
	}
	return bgCode + colorCode(fg, false) + " " + text + " " + reset
}

// Hyperlink wraps text in an OSC 8 hyperlink pointing at url. Claude Code
// re-emits OSC 8, so the link survives into the rendered status line. The
// sequence occupies zero display columns and Truncate never cuts inside it.
// Empty text or url returns text unchanged.
func Hyperlink(text, url string) string {
	if text == "" || url == "" {
		return text
	}
	return linkOpen + sanitizeURI(url) + st + text + linkClose
}

// sanitizeURI drops the control bytes that would terminate the OSC 8 sequence
// carrying the URI, or make Claude Code's hyperlink pattern reject it.
func sanitizeURI(url string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, url)
}

// fractionalBlocks maps 1/8th increments to Unicode left-block characters.
// Index 0 = empty (no partial block), index 8 = full block.
var fractionalBlocks = [9]string{
	"", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█",
}

// ProgressBar renders a borderless progress bar with 1/8th character
// precision via Unicode fractional block elements.
// percent is clamped to [0, 100]. width is the total display width.
// The empty portion uses spaces so the segment's ANSI background color
// serves as the track — fractional blocks blend seamlessly since their
// unfilled side also shows the background color.
func ProgressBar(percent, width int) string {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	if width < 1 {
		return ""
	}

	// Total units in 1/8th character granularity.
	totalEighths := width * 8
	filledEighths := totalEighths * percent / 100

	fullBlocks := filledEighths / 8
	remainder := filledEighths % 8
	emptyBlocks := width - fullBlocks
	if remainder > 0 {
		emptyBlocks--
	}

	return strings.Repeat("█", fullBlocks) + fractionalBlocks[remainder] + strings.Repeat(" ", emptyBlocks)
}
