//go:build integration

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/render"
)

// integrationColumns is wide enough that nothing in the payload below has to
// be truncated, so the assertions are about what we render rather than about
// the width budget.
const integrationColumns = 200

// buildCCSL builds the binary under test once per test.
func buildCCSL(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "ccsl_test")
	build := exec.Command("go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s %v", out, err)
	}
	return binary
}

// runCCSL pipes payload to the built binary and returns its stdout.
//
// HOME points at a throwaway directory: the binary resolves its layout from
// the user's config, and without this the developer's own ~/.claude/ccsl would
// decide what this test sees. The terminal variables are pinned for the same
// reason.
func runCCSL(t *testing.T, binary, payload string) string {
	t.Helper()

	home := t.TempDir()
	cmd := exec.Command(binary)
	cmd.Stdin = strings.NewReader(payload)
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"COLUMNS="+strconv.Itoa(integrationColumns),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"NO_COLOR=",
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Exit status is the contract: Claude Code discards our stdout entirely
	// when the command exits non-zero.
	if err := cmd.Run(); err != nil {
		t.Fatalf("ccsl exited non-zero: %v\nstderr: %s", err, stderr.String())
	}
	return stdout.String()
}

// assertRowsWellFormed checks what Claude Code's line handling depends on: it
// trims each row it receives and deletes the empty ones, so a blank row or one
// with leading whitespace silently moves the rows below it.
func assertRowsWellFormed(t *testing.T, output string) []string {
	t.Helper()
	if output == "" {
		return nil
	}
	rows := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	for i, row := range rows {
		if strings.TrimSpace(render.StripANSI(row)) == "" {
			t.Errorf("row %d is blank; Claude Code deletes it", i)
		}
		if strings.ContainsRune(row, '\r') {
			t.Errorf("row %d contains a carriage return: %q", i, row)
		}
		if row != strings.TrimLeft(row, " \t") {
			t.Errorf("row %d starts with whitespace Claude Code will trim: %q", i, row)
		}
		if w := render.DisplayWidth(row); w > render.ContentWidth(integrationColumns, 0) {
			t.Errorf("row %d is %d columns wide, budget is %d", i, w, render.ContentWidth(integrationColumns, 0))
		}
	}
	return rows
}

// The payload omits "version" on purpose: that field is what turns on the npm
// dist-tag lookup, and this test must not depend on the network.
const integrationPayload = `{"cwd":"/tmp/test",` +
	`"model":{"id":"claude-opus-4-6","display_name":"Opus 4.6"},` +
	`"pr":{"number":42,"url":"https://github.com/ming-claude/ccsl/pull/42","review_state":"changes_requested"},` +
	`"context_window":{"used_percentage":45,"context_window_size":200000,` +
	`"current_usage":{"input_tokens":8000,"output_tokens":1200,"cache_creation_input_tokens":500,"cache_read_input_tokens":200}},` +
	`"cost":{"total_cost_usd":0.42,"total_duration_ms":120000,"total_api_duration_ms":5000}}`

func TestEndToEnd(t *testing.T) {
	output := runCCSL(t, buildCCSL(t), integrationPayload)
	rows := assertRowsWellFormed(t, output)

	if len(rows) < 2 {
		t.Errorf("expected the default preset's multiple rows, got %d", len(rows))
	}

	visible := render.StripANSI(output)
	checks := []struct {
		name     string
		contains string
	}{
		{"model name", "Opus 4.6"},
		{"context percentage", "45%"},
		{"cost", "$0.42"},
		{"pull request number", "#42"},
		{"pull request review state", "changes"},
	}
	for _, check := range checks {
		if !strings.Contains(visible, check.contains) {
			t.Errorf("missing %s (%q) in output:\n%s", check.name, check.contains, visible)
		}
	}
}

// Anything that is not a usable payload has to exit 0 and print nothing: a
// partial row is worse than none, and a non-zero exit blanks the whole line.
func TestEndToEnd_UnusableInput(t *testing.T) {
	binary := buildCCSL(t)
	for _, tc := range []struct {
		name    string
		payload string
	}{
		{"empty stdin", ""},
		{"malformed json", `{"cwd": "/tmp", "model": {`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if out := runCCSL(t, binary, tc.payload); out != "" {
				t.Errorf("expected no output, got %q", out)
			}
		})
	}
}
