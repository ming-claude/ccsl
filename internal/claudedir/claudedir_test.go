package claudedir

import (
	"path/filepath"
	"testing"
)

func TestDir_DefaultsToHomeDotClaude(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvVar, "")

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if want := filepath.Join(home, ".claude"); got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
}

func TestDir_HonorsClaudeConfigDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	custom := t.TempDir()
	t.Setenv(EnvVar, custom)

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if got != custom {
		t.Errorf("Dir = %q, want %q", got, custom)
	}

	settings, err := SettingsPath()
	if err != nil {
		t.Fatalf("SettingsPath: %v", err)
	}
	if want := filepath.Join(custom, "settings.json"); settings != want {
		t.Errorf("SettingsPath = %q, want %q", settings, want)
	}

	p, err := Path("ccsl", "cache")
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if want := filepath.Join(custom, "ccsl", "cache"); p != want {
		t.Errorf("Path = %q, want %q", p, want)
	}
}

func TestGlobalConfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvVar, "")
	if got, _ := GlobalConfigPath(); got != filepath.Join(home, ".claude.json") {
		t.Errorf("default GlobalConfigPath = %q, want ~/.claude.json (not under ~/.claude)", got)
	}

	custom := t.TempDir()
	t.Setenv(EnvVar, custom)
	if got, _ := GlobalConfigPath(); got != filepath.Join(custom, ".claude.json") {
		t.Errorf("GlobalConfigPath with %s = %q", EnvVar, got)
	}
}
