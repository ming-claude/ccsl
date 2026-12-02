package transcript

import (
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkParse runs against a transcript the size of a long real session
// (5 MB), because that is the shape that matters: Claude Code re-runs this
// binary on every assistant message, against a file that only grows.
func BenchmarkParse(b *testing.B) {
	src, err := os.ReadFile(testdataPath("session.jsonl"))
	if err != nil {
		b.Fatal(err)
	}

	const target = 5 << 20
	path := filepath.Join(b.TempDir(), "large.jsonl")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	for n := 0; n < target; n += len(src) {
		if _, err := f.Write(src); err != nil {
			b.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		b.Fatal(err)
	}

	b.Setenv("HOME", b.TempDir())
	b.Setenv("CLAUDE_CONFIG_DIR", "")
	b.SetBytes(info.Size())
	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		if _, err := Parse(path); err != nil {
			b.Fatal(err)
		}
	}
}
