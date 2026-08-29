// Package fsatomic writes files atomically.
//
// Several Claude Code windows render their status line on the same debounce
// tick, so every write here happens concurrently with itself. A staging file
// named after its destination would be opened by all of them at once and the
// published file would end up holding spliced bytes, so the staging name comes
// from os.CreateTemp instead.
package fsatomic

import (
	"fmt"
	"os"
	"path/filepath"
)

// Write publishes data to path atomically: it stages the bytes in a uniquely
// named temporary file in the same directory, syncs them, and renames over the
// destination. The parent directory is created with dirPerm if missing.
func Write(path string, data []byte, perm, dirPerm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmp := f.Name()

	// From here on every failure removes the staging file, including the ones
	// that leave it half-written.
	if err := writeAndSync(f, data, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("publish %s: %w", path, err)
	}
	return nil
}

func writeAndSync(f *os.File, data []byte, perm os.FileMode) error {
	defer func() { _ = f.Close() }()

	// CreateTemp always makes the file 0600; widen it only if asked, and do so
	// before the rename so the published file never appears with the wrong mode.
	if perm != 0o600 {
		if err := f.Chmod(perm); err != nil {
			return fmt.Errorf("chmod %s: %w", f.Name(), err)
		}
	}
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", f.Name(), err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", f.Name(), err)
	}
	return nil
}
