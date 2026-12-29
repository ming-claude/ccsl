package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/render"
)

// statuslineTestColumns is the terminal width these tests assume unless one of
// them is specifically about a narrow terminal.
const statuslineTestColumns = 120

// statuslineOpts describes one drive of RunStatusline.
type statuslineOpts struct {
	// payload is written to stdin verbatim, so a test can hand over bytes
	// that are not JSON at all.
	payload string
	// columns is the terminal width; zero means statuslineTestColumns.
	columns int
	// preset, when set, is written to the throwaway HOME as the user's choice.
	preset string
}

// statuslineRun is what one drive produced.
type statuslineRun struct {
	// raw is everything RunStatusline wrote to stdout, unmodified.
	raw string
	// lines is raw split on newlines with the trailing terminator removed —
	// exactly the rows Claude Code would parse.
	lines []string
	// contentWidth is the budget those rows had to fit in.
	contentWidth int
}

// driveStatusline runs the whole status line path against a throwaway HOME and
// returns what it wrote.
//
// RunStatusline takes no arguments and returns nothing: it reads os.Stdin,
// writes os.Stdout and resolves its configuration from the user's home
// directory. Driving it therefore means replacing all three. The temporary
// HOME also keeps the debug record and the payload snapshot out of the
// developer's own ~/.claude.
func driveStatusline(t *testing.T, o statuslineOpts) statuslineRun {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	columns := o.columns
	if columns == 0 {
		columns = statuslineTestColumns
	}
	// Pin everything the width and the palette are derived from, so a failure
	// means the pipeline changed rather than the terminal the test ran in.
	t.Setenv("COLUMNS", strconv.Itoa(columns))
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")

	if o.preset != "" {
		dir := filepath.Join(home, ".claude", "ccsl")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir config dir: %v", err)
		}
		body := `{"preset":` + strconv.Quote(o.preset) + `}`
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
	}

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}

	origIn, origOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	defer func() { os.Stdin, os.Stdout = origIn, origOut }()

	// Claude Code writes the payload and closes the pipe; anything else makes
	// the reader wait for an EOF that never comes.
	go func() {
		_, _ = io.WriteString(inW, o.payload)
		_ = inW.Close()
	}()

	// Drain concurrently: a status line wider than the pipe buffer would
	// otherwise deadlock the write.
	captured := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(outR)
		captured <- string(b)
	}()

	RunStatusline()

	if err := outW.Close(); err != nil {
		t.Fatalf("close stdout pipe: %v", err)
	}
	raw := <-captured
	_ = outR.Close()
	_ = inR.Close()

	run := statuslineRun{raw: raw, contentWidth: render.ContentWidth(columns, 0)}
	if raw != "" {
		run.lines = strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	}
	return run
}

// assertStatuslineWellFormed checks the properties Claude Code's own handling of our
// output depends on. It trims every line it receives and deletes the empty
// ones, so a blank row, a stray carriage return or a leading space silently
// moves or erases a row rather than producing a visible defect.
func assertStatuslineWellFormed(t *testing.T, run statuslineRun) {
	t.Helper()

	for i, line := range run.lines {
		if line == "" || strings.TrimSpace(render.StripANSI(line)) == "" {
			t.Errorf("line %d is blank; Claude Code deletes it and shifts every row below", i)
		}
		if strings.ContainsAny(line, "\r\n") {
			t.Errorf("line %d contains a carriage return or newline: %q", i, line)
		}
		if line != strings.TrimLeft(line, " \t") {
			t.Errorf("line %d starts with whitespace Claude Code will trim: %q", i, line)
		}
		if w := render.DisplayWidth(line); w > run.contentWidth {
			t.Errorf("line %d is %d columns wide, budget is %d: %q", i, w, run.contentWidth, line)
		}
	}
}

// statuslineVisible returns everything the terminal would show, with our own
// escape sequences removed.
func statuslineVisible(run statuslineRun) string {
	return render.StripANSI(run.raw)
}

// richStatuslinePayload exercises every group the presets place that does not need a
// transcript on disk. It deliberately omits "version": that field is what
// turns on the npm dist-tag lookup, and these tests must not reach the
// network.
const richStatuslinePayload = `{
  "cwd": "/home/dev/projects/ccsl",
  "session_id": "9f1c0b2a-0000-4000-8000-000000000001",
  "session_name": "overhaul",
  "model": {"id": "claude-opus-4-6", "display_name": "Opus 4.6 (1M context)"},
  "effort": {"level": "high"},
  "fast_mode": true,
  "thinking": {"enabled": false},
  "workspace": {
    "current_dir": "/home/dev/projects/ccsl",
    "project_dir": "/home/dev/projects/ccsl",
    "git_worktree": "overhaul",
    "repo": {"host": "github.com", "owner": "ming-claude", "name": "ccsl"}
  },
  "pr": {"number": 42, "url": "https://github.com/ming-claude/ccsl/pull/42", "review_state": "changes_requested"},
  "cost": {
    "total_cost_usd": 0.42,
    "total_duration_ms": 120000,
    "total_api_duration_ms": 5000,
    "total_lines_added": 210,
    "total_lines_removed": 64
  },
  "context_window": {
    "total_input_tokens": 9700,
    "total_output_tokens": 1200,
    "context_window_size": 200000,
    "current_usage": {
      "input_tokens": 8000,
      "output_tokens": 1200,
      "cache_creation_input_tokens": 500,
      "cache_read_input_tokens": 200
    },
    "used_percentage": 45,
    "remaining_percentage": 55
  },
  "output_style": {"name": "explanatory"},
  "vim": {"mode": "NORMAL"}
}`

func TestRunStatusline_RendersWellFormedOutput(t *testing.T) {
	run := driveStatusline(t, statuslineOpts{payload: richStatuslinePayload})

	if len(run.lines) == 0 {
		t.Fatal("a well-formed payload produced no output at all")
	}
	assertStatuslineWellFormed(t, run)

	text := statuslineVisible(run)
	for _, want := range []string{"Opus 4.6", "$0.42", "45%"} {
		if !strings.Contains(text, want) {
			t.Errorf("output is missing %q:\n%s", want, text)
		}
	}
}

func TestRunStatusline_PromptCacheWithoutRateLimits(t *testing.T) {
	const payload = `{"prompt_cache":{"warm":true,"caching_observed":true,"hit_ratio":0.98}}`
	run := driveStatusline(t, statuslineOpts{payload: payload})
	assertStatuslineWellFormed(t, run)

	text := statuslineVisible(run)
	if !strings.Contains(text, "98% hit") {
		t.Errorf("missing prompt cache hit ratio:\n%s", text)
	}
	for _, unwelcome := range []string{"loading...", "0%"} {
		if strings.Contains(text, unwelcome) {
			t.Errorf("unexpected usage placeholder %q without rate_limits:\n%s", unwelcome, text)
		}
	}
}

// Every preset must survive the same payload: a preset is a layout, and a
// layout that produces a malformed row breaks the status line for everyone on
// it. This is also what keeps a preset from naming a group or child that no
// longer exists — such a name renders nothing, and the widths below would not
// notice, but the group list is checked by TestRegistryInvariants.
func TestRunStatusline_EveryPreset(t *testing.T) {
	for _, preset := range []string{"minimal", "standard", "full", "dev"} {
		t.Run(preset, func(t *testing.T) {
			run := driveStatusline(t, statuslineOpts{payload: richStatuslinePayload, preset: preset})
			if len(run.lines) == 0 {
				t.Fatalf("preset %q produced no output", preset)
			}
			assertStatuslineWellFormed(t, run)
		})
	}
}

// A terminal narrow enough to force the width budget to drop and truncate
// cells must still produce rows that fit.
func TestRunStatusline_NarrowTerminal(t *testing.T) {
	for _, columns := range []int{40, 60, 80} {
		t.Run(strconv.Itoa(columns), func(t *testing.T) {
			run := driveStatusline(t, statuslineOpts{payload: richStatuslinePayload, columns: columns})
			assertStatuslineWellFormed(t, run)
		})
	}
}

// Claude Code nulls current_usage and used_percentage until the first API
// response of a session, and again after /compact. The two mean opposite
// things: before the first call the window really is empty, while after
// /compact it is emphatically not, and the transcript is the only source left.
// Reading either as "no data" hid the context cell entirely; reading both as
// zero put a confident wrong number on the line.
func TestRunStatusline_NullContextUsage(t *testing.T) {
	const withoutTranscript = `{
  "cwd": "/home/dev/projects/ccsl",
  "model": {"id": "claude-opus-4-6", "display_name": "Opus 4.6"},
  "context_window": {
    "total_input_tokens": 0,
    "total_output_tokens": 0,
    "context_window_size": 200000,
    "current_usage": null,
    "used_percentage": null,
    "remaining_percentage": null
  }
}`

	t.Run("fresh session reads as empty", func(t *testing.T) {
		run := driveStatusline(t, statuslineOpts{payload: withoutTranscript})
		assertStatuslineWellFormed(t, run)

		text := statuslineVisible(run)
		if !strings.Contains(text, "0%") {
			t.Errorf("context cell vanished on a session that has not called the API:\n%s", text)
		}
	})

	// The session totals are lifetime counters. They grow forever and say
	// nothing about how full the window is, so they must never stand in for it.
	t.Run("session totals are not occupancy", func(t *testing.T) {
		payload := strings.Replace(withoutTranscript,
			`"total_input_tokens": 0`, `"total_input_tokens": 900000`, 1)
		run := driveStatusline(t, statuslineOpts{payload: payload})
		assertStatuslineWellFormed(t, run)

		text := statuslineVisible(run)
		if strings.Contains(text, "900k") || strings.Contains(text, "450%") {
			t.Errorf("cumulative session tokens leaked into the context cell:\n%s", text)
		}
		if !strings.Contains(text, "0/200k") {
			t.Errorf("expected an empty window, got:\n%s", text)
		}
	})
}

// Anything that is not a usable payload must leave stdout untouched. A partial
// row is worse than none: Claude Code renders whatever we print.
func TestRunStatusline_UnusableInput(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"malformed json", `{"cwd": "/tmp", "model": {`},
		{"not json at all", "this is not json\n"},
		{"empty stdin", ""},
		{"json but not an object", `["cwd"]`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := driveStatusline(t, statuslineOpts{payload: tc.payload})
			if run.raw != "" {
				t.Errorf("unusable input produced output: %q", run.raw)
			}
		})
	}
}

// A payload carrying nothing but the mandatory members still has to render:
// the segments whose data is missing drop out and the rest of the row stands.
// An empty object also proves the process survives a payload in which every
// optional field is absent.
func TestRunStatusline_MinimalPayload(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"empty object", `{}`},
		{"cwd only", `{"cwd": "/home/dev/projects/ccsl"}`},
		{"nulled optionals", `{"cwd": "/tmp", "model": null, "cost": null, "context_window": null, "rate_limits": null}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := driveStatusline(t, statuslineOpts{payload: tc.payload})
			// The clock renders unconditionally, so silence here would mean
			// the pipeline gave up rather than degraded.
			if len(run.lines) == 0 {
				t.Fatal("a sparse payload produced no output at all")
			}
			assertStatuslineWellFormed(t, run)
		})
	}
}

// Payload strings reach the terminal. A newline in one splits a row in half, a
// control byte moves the cursor and an ESC desynchronises the width budget, so
// they are stripped where the payload is parsed.
func TestRunStatusline_StripsControlCharactersFromPayload(t *testing.T) {
	// The display name carries a BEL, a backspace, a DEL, a newline and a
	// complete SGR sequence. Stripping the ESC leaves "[7m" as ordinary text,
	// which is what proves the sequence was defused rather than passed
	// through: a surviving ESC would make the whole sequence invisible.
	const payload = `{
  "cwd": "/home/dev/projects/ccsl",
  "model": {"id": "claude-opus-4-6", "display_name": "Op\u0007us\u0008\u001b[7m 4.6\u007f\nNEXT"}
}`

	run := driveStatusline(t, statuslineOpts{payload: payload})
	assertStatuslineWellFormed(t, run)

	if strings.ContainsAny(run.raw, "\u0007\u0008\u007f") {
		t.Errorf("control characters from the payload reached stdout: %q", run.raw)
	}
	if want := "Opus[7m 4.6NEXT"; !strings.Contains(statuslineVisible(run), want) {
		t.Errorf("expected the sanitized name %q in:\n%s", want, statuslineVisible(run))
	}
}
