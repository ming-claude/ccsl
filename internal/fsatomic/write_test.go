package fsatomic

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWrite_CreatesFileAndDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "out.json")
	if err := Write(path, []byte("hello"), 0o600, 0o700); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("content = %q, want %q", got, "hello")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestWrite_WidensPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := Write(path, []byte("x"), 0o644, 0o755); err != nil {
		t.Fatalf("Write: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", fi.Mode().Perm())
	}
}

func TestWrite_Overwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	for _, want := range []string{"first", "second-and-longer", "3"} {
		if err := Write(path, []byte(want), 0o600, 0o700); err != nil {
			t.Fatalf("Write(%q): %v", want, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if string(got) != want {
			t.Errorf("content = %q, want %q", got, want)
		}
	}
}

// The published file must always be one writer's complete payload, never a
// splice of two. Distinct lengths make a spliced result detectable.
func TestWrite_ConcurrentWritersNeverSplice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	payloads := make([][]byte, 12)
	for i := range payloads {
		payloads[i] = bytes.Repeat([]byte{byte('a' + i)}, 200+i*97)
	}

	var wg sync.WaitGroup
	for round := range 8 {
		for i, p := range payloads {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := Write(path, p, 0o600, 0o700); err != nil {
					t.Errorf("round %d writer %d: %v", round, i, err)
				}
			}()
		}
		wg.Wait()

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if !matchesOnePayload(got, payloads) {
			t.Fatalf("round %d: published file is not any single payload (len %d)", round, len(got))
		}
	}

	// No staging files may survive.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("leftover files in target dir: %v", names)
	}
}

func matchesOnePayload(got []byte, payloads [][]byte) bool {
	for _, p := range payloads {
		if bytes.Equal(got, p) {
			return true
		}
	}
	return false
}
