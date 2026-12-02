package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/input"
)

// writeUserConfig plants a ccsl config under a fake HOME.
func writeUserConfig(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".claude", "ccsl")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func payloadReader(json string) readPayload {
	return func() (*input.StdinData, []byte, error) {
		return input.ReadFrom(strings.NewReader(json))
	}
}

// The doctor exists because every other failure path in this program is
// silent. It must therefore never be the thing that fails.
func TestRunDoctor_NoPayload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	var buf bytes.Buffer
	runDoctor(&buf, func() (*input.StdinData, []byte, error) { return nil, nil, nil })

	got := buf.String()
	for _, want := range []string{"payload:", "settings:", "config:", "width:"} {
		if !strings.Contains(got, want) {
			t.Errorf("report is missing the %q section:\n%s", want, got)
		}
	}
	if strings.Contains(got, "groups:") {
		t.Error("reported on groups without a payload to render")
	}
}

func TestRunDoctor_WithPayload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("COLUMNS", "120")

	var buf bytes.Buffer
	runDoctor(&buf, payloadReader(`{
		"cwd": "/tmp",
		"session_id": "abcdef123456",
		"version": "2.1.250",
		"model": {"id": "claude-opus-5", "display_name": "Opus 5"},
		"workspace": {"current_dir": "/tmp", "project_dir": "/tmp"},
		"context_window": {"context_window_size": 200000, "used_percentage": 42,
		                   "current_usage": {"input_tokens": 84000}},
		"cost": {"total_cost_usd": 1.5}
	}`))

	got := buf.String()
	for _, want := range []string{"session abcdef12", "Claude Code 2.1.250", "groups:", "output:", "fetch:"} {
		if !strings.Contains(got, want) {
			t.Errorf("report is missing %q:\n%s", want, got)
		}
	}
	// Every group in the layout must be accounted for, rendered or not.
	if !strings.Contains(got, "model") {
		t.Errorf("report does not mention the model group:\n%s", got)
	}
}

// An unset refreshInterval freezes every time-based segment while the session
// is idle. That is the single most common reason a clock "does not work", so
// the doctor has to call it out rather than leave the user guessing.
func TestRunDoctor_WarnsAboutRefreshInterval(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	var buf bytes.Buffer
	runDoctor(&buf, func() (*input.StdinData, []byte, error) { return nil, nil, nil })

	if !strings.Contains(buf.String(), "refreshInterval  unset") {
		t.Errorf("no warning about the missing refreshInterval:\n%s", buf.String())
	}
}

func TestRunDoctor_MalformedPayload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	var buf bytes.Buffer
	runDoctor(&buf, payloadReader("this is not json"))

	got := buf.String()
	if !strings.Contains(got, "could not read stdin") {
		t.Errorf("did not report the unreadable payload:\n%s", got)
	}
	// It must still report on the configuration it can see.
	if !strings.Contains(got, "config:") {
		t.Errorf("stopped at the bad payload instead of reporting the config:\n%s", got)
	}
}

// A group name that does not resolve is skipped in silence by the renderer.
// The doctor is the only place that says so.
func TestRunDoctor_NamesUnknownGroups(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	writeUserConfig(t, home, `{"lines": [["model", "not-a-real-group"]]}`)

	var buf bytes.Buffer
	runDoctor(&buf, payloadReader(`{"cwd":"/tmp","session_id":"s","model":{"display_name":"Opus"}}`))

	if !strings.Contains(buf.String(), "NOT A GROUP") {
		t.Errorf("unknown group was not reported:\n%s", buf.String())
	}
}
