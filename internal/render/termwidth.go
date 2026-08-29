package render

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// hostFramePad is the width Claude Code's footer row consumes around the
// status line regardless of configuration: paddingX=2 on each side.
const hostFramePad = 4

// TerminalWidth resolves the terminal's column count.
//
// override wins when positive — a caller that was told the width (the
// subagent status line receives a `columns` field) must not have it guessed.
// Otherwise COLUMNS, which Claude Code sets from its own terminal before
// spawning us and is therefore authoritative. The ioctl probes only help when
// the binary is run straight from a shell: under Claude Code stdout and stderr
// are pipes, and /dev/tty reports the whole terminal rather than the columns
// the status line may use. def is the last resort.
func TerminalWidth(override, def int) int {
	if override > 0 {
		return override
	}
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 {
		return n
	}
	if w := ioctlWidth(os.Stdout.Fd()); w > 0 {
		return w
	}
	if w := ioctlWidth(os.Stderr.Fd()); w > 0 {
		return w
	}
	if f, err := os.Open("/dev/tty"); err == nil {
		w := ioctlWidth(f.Fd())
		_ = f.Close()
		if w > 0 {
			return w
		}
	}
	return def
}

// ContentWidth returns the columns a status line may occupy on a terminal of
// termWidth columns when Claude Code's `statusLine.padding` setting is
// padding: the host wraps the footer row in paddingX=2 on each side and the
// status line box adds padding columns on each side of that.
//
//	usable = termWidth - 4 - 2*padding
//
// Content wider than the result is truncated by the host, which cuts to
// usable-1 columns and writes "…" in the last one. The result is never
// negative.
func ContentWidth(termWidth, padding int) int {
	w := termWidth - hostFramePad - 2*padding
	if w < 0 {
		return 0
	}
	return w
}

func ioctlWidth(fd uintptr) int {
	ws, err := unix.IoctlGetWinsize(int(fd), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 {
		return 0
	}
	return int(ws.Col)
}
