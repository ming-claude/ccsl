// Package snapshot mirrors the Claude Code statusline payload to
// ~/.claude/statusline-snapshot.json so external tools (menu-bar apps,
// dashboards) can read the live session state without installing their own
// statusline bridge.
//
// The payload is written verbatim: it is the raw JSON Claude Code pipes to the
// statusline on stdin, so any tool reading Claude Code's standard fields
// (model, cost, context_window, rate_limits, ...) works unchanged. Freshness is
// conveyed by the file's mtime.
package snapshot

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ming-claude/ccsl/internal/fsatomic"
)

// FileName is the fixed filename external tools look for under ~/.claude.
const FileName = "statusline-snapshot.json"

// Path returns the absolute path to the snapshot file
// (~/.claude/statusline-snapshot.json).
func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, ".claude", FileName), nil
}

// Write publishes data to the snapshot file, creating ~/.claude if needed.
// The bytes are written verbatim, with no re-encoding.
//
// The file carries the same session metadata as the debug log — session id,
// paths, cost — so it gets the same 0600 as that log rather than the umask's
// default, which would leave it readable by every account on the machine.
func Write(data []byte) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return fsatomic.Write(path, data, 0o600, 0o700)
}
