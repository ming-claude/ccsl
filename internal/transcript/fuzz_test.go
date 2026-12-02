package transcript

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// FuzzParse feeds arbitrary bytes through the whole reader. The transcript is
// written by another process while we read it, so a torn line, a truncated
// tail or a line of unexpected shape are all reachable in production.
func FuzzParse(f *testing.F) {
	real, err := os.ReadFile(testdataPath("session.jsonl"))
	if err != nil {
		f.Fatal(err)
	}
	for _, l := range bytes.SplitN(real, []byte("\n"), 12) {
		f.Add(l)
	}
	f.Add(real[:len(real)/3])
	f.Add([]byte(`{"type":"assistant","message":{"content":"a string","usage":{"input_tokens":1}}}`))
	f.Add([]byte(`{"type":"user","message":{"content":[{"type":"tool_result"}]}}`))
	f.Add([]byte("{}\n\n{\"type\":\"cost-state\"}\n"))
	f.Add([]byte(`{"type":"assistant","message":{"usage":{"iterations":[{},{}]}}}`))

	f.Fuzz(func(t *testing.T, in []byte) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		path := filepath.Join(t.TempDir(), "fuzz.jsonl")
		if err := os.WriteFile(path, in, 0o600); err != nil {
			t.Fatal(err)
		}

		data, err := Parse(path)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if data == nil {
			t.Fatal("Parse returned nil for an existing file")
		}
		if data.SkippedLines > bytes.Count(in, []byte("\n"))+1 {
			t.Errorf("SkippedLines = %d, more than there are lines", data.SkippedLines)
		}
		if got, want := len(data.ActiveTools), len(data.ToolStats); got > 0 && want == 0 {
			t.Errorf("%d active tools but no tool ever counted", got)
		}

		// Parsing is a pure function of the bytes.
		again, err := Parse(path)
		if err != nil {
			t.Fatalf("Parse (second): %v", err)
		}
		if !reflect.DeepEqual(data, again) {
			t.Error("two parses of the same file disagree")
		}
	})
}
