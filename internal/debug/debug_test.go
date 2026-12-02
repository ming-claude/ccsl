package debug

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/config"
)

// useTempHome points the log at a throwaway home. pathOnce means the path is
// resolved once per process, so it is reset alongside it.
func useTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	logPath = filepath.Join(home, ".claude", "ccsl", "debug.jsonl")
	pathOnce.Do(func() {})

	SetEnabled(true)
	t.Cleanup(func() { SetEnabled(false) })
	return logPath
}

func readEntries(t *testing.T, path string) []Entry {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	var out []Entry
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		var e Entry
		if err := gojson.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("log line is not valid JSON (%v): %s", err, line)
		}
		out = append(out, e)
	}
	return out
}

func TestSetEnabled(t *testing.T) {
	SetEnabled(false)
	if Enabled() {
		t.Error("Enabled() is true after SetEnabled(false)")
	}
	SetEnabled(true)
	defer SetEnabled(false)
	if !Enabled() {
		t.Error("Enabled() is false after SetEnabled(true)")
	}
}

func TestRecord_WritesEntry(t *testing.T) {
	path := useTempHome(t)

	rec := Start()
	rec.Input([]byte(`{"session_id":"s1"}`), &config.Config{
		Style: "nerd-font", Preset: "standard", Theme: "catppuccin",
		Lines: [][]string{{"model"}},
	})
	rec.Result(&ResultInfo{
		TermWidth: 120, ContentWidth: 116,
		Timings:     map[string]int64{"git": 7},
		OutputLines: []string{"one"},
		DurationMs:  12,
	})
	rec.Flush()

	entries := readEntries(t, path)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.ConfigStyle != "nerd-font" || e.TermWidth != 120 || e.ContentWidth != 116 {
		t.Errorf("entry did not carry the run's shape: %+v", e)
	}
	if e.FetchMs["git"] != 7 {
		t.Errorf("fetch timing missing: %+v", e.FetchMs)
	}
	if e.Timestamp == "" {
		t.Error("entry has no timestamp")
	}
}

func TestRecord_DisabledWritesNothing(t *testing.T) {
	path := useTempHome(t)
	SetEnabled(false)

	rec := Start()
	rec.Result(&ResultInfo{TermWidth: 80})
	rec.Flush()

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("log was written while debug mode was off (stat err: %v)", err)
	}
}

// The runs worth diagnosing are the ones that fail, so a panicking run must
// still leave a record. This is why Flush is deferred rather than called on
// the success path.
func TestRecord_SurvivesPanic(t *testing.T) {
	path := useTempHome(t)

	func() {
		rec := Start()
		defer rec.Flush()
		defer func() {
			if r := recover(); r != nil {
				rec.Panicked(r)
			}
		}()
		rec.Input([]byte(`{}`), nil)
		panic("render exploded")
	}()

	entries := readEntries(t, path)
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	if !strings.Contains(entries[0].Panic, "render exploded") {
		t.Errorf("panic not recorded: %+v", entries[0])
	}
}

func TestRecord_ConfigProblemsAreRecorded(t *testing.T) {
	path := useTempHome(t)

	rec := Start()
	rec.Input(nil, &config.Config{Problems: []string{`parse config.json: bad token`}})
	rec.Flush()

	entries := readEntries(t, path)
	if len(entries) != 1 || len(entries[0].Problems) != 1 {
		t.Fatalf("config problems missing: %+v", entries)
	}
}

// Each record must reach the file in a single write. Two writes let a
// concurrent process interleave between them and corrupt the JSONL.
func TestRecord_ConcurrentWritesStayParseable(t *testing.T) {
	path := useTempHome(t)

	const writers = 16
	done := make(chan struct{})
	for i := range writers {
		go func() {
			defer func() { done <- struct{}{} }()
			rec := Start()
			rec.Result(&ResultInfo{
				TermWidth:   i,
				OutputLines: []string{strings.Repeat("x", 50+i*13)},
			})
			rec.Flush()
		}()
	}
	for range writers {
		<-done
	}

	entries := readEntries(t, path) // fails the test if any line is not valid JSON
	if len(entries) != writers {
		t.Errorf("got %d entries, want %d", len(entries), writers)
	}
}

func TestRecord_RotatesAtCap(t *testing.T) {
	path := useTempHome(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// One byte under the cap, so the next record must push it over.
	if err := os.WriteFile(path, make([]byte, maxLogBytes-1), 0o600); err != nil {
		t.Fatalf("seed log: %v", err)
	}

	rec := Start()
	rec.Result(&ResultInfo{TermWidth: 80})
	rec.Flush()

	if _, err := os.Stat(path + ".1"); err != nil {
		t.Errorf("log was not rotated: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat new log: %v", err)
	}
	if fi.Size() >= maxLogBytes {
		t.Errorf("new log is %d bytes; rotation did not start a fresh file", fi.Size())
	}
}

// The log carries the whole payload — session id, paths, cost — so it must not
// be readable by other accounts on the machine.
func TestLogFile_Permissions(t *testing.T) {
	path := useTempHome(t)

	rec := Start()
	rec.Result(&ResultInfo{TermWidth: 80})
	rec.Flush()

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("log mode is %v, want 0600", fi.Mode().Perm())
	}
}

// resolvePath runs the real path resolution afresh: pathOnce caches it per
// process, so both are reset around the call.
func resolvePath(t *testing.T) string {
	t.Helper()
	logPath, pathOnce = "", sync.Once{}
	t.Cleanup(func() { logPath, pathOnce = "", sync.Once{} })
	initPaths()
	return logPath
}

func TestPaths_UnderHomeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	if got, want := resolvePath(t), filepath.Join(home, ".claude", "ccsl", "debug.jsonl"); got != want {
		t.Errorf("log path = %q, want %q", got, want)
	}
}

func TestPaths_HonorsClaudeConfigDir(t *testing.T) {
	custom := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", custom)

	if got, want := resolvePath(t), filepath.Join(custom, "ccsl", "debug.jsonl"); got != want {
		t.Errorf("log path = %q, want %q", got, want)
	}
}
