// Package claudedir resolves Claude Code's config directory the way Claude
// Code itself does: $CLAUDE_CONFIG_DIR when set and non-empty, otherwise
// ~/.claude. Everything ccsl keeps beside Claude Code — settings.json, its own
// config/cache/debug log under ccsl/, the statusline snapshot — hangs off it,
// so a relocated Claude Code profile carries its statusline with it.
package claudedir

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnvVar is the environment variable Claude Code reads to relocate ~/.claude.
const EnvVar = "CLAUDE_CONFIG_DIR"

// Dir returns Claude Code's config directory. Like Claude Code, a non-empty
// $CLAUDE_CONFIG_DIR is used verbatim (no ~ expansion).
func Dir() (string, error) {
	if d := os.Getenv(EnvVar); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, ".claude"), nil
}

// Path joins elem onto Dir().
func Path(elem ...string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{dir}, elem...)...), nil
}

// SettingsPath returns the path to Claude Code's user settings.json.
func SettingsPath() (string, error) {
	return Path("settings.json")
}

// GlobalConfigPath returns Claude Code's global state file, .claude.json. It
// sits in $CLAUDE_CONFIG_DIR when that is set, but otherwise in the home
// directory itself (~/.claude.json), not under ~/.claude.
func GlobalConfigPath() (string, error) {
	if d := os.Getenv(EnvVar); d != "" {
		return filepath.Join(d, ".claude.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, ".claude.json"), nil
}
