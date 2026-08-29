package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	gojson "github.com/goccy/go-json"
)

func TestResolve_DefaultsWhenNilUserConfig(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	cfg := Resolve(nil)

	// Default preset/theme/style.
	if cfg.Preset != "standard" {
		t.Errorf("got preset %q, want %q", cfg.Preset, "standard")
	}
	if cfg.Theme != "catppuccin-block" {
		t.Errorf("got theme %q, want %q", cfg.Theme, "catppuccin-block")
	}
	if cfg.Style != "nerd-font" {
		t.Errorf("got style %q, want %q", cfg.Style, "nerd-font")
	}

	// Lines from standard preset.
	if len(cfg.Lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(cfg.Lines))
	}

	// Theme colors should be populated.
	if len(cfg.ThemeColors) == 0 {
		t.Error("expected non-empty ThemeColors")
	}

	// Separator from block theme (empty string separator is valid; SeparatorSet should be true).
	if !cfg.SeparatorSet {
		t.Error("expected SeparatorSet=true from block theme with explicit separator")
	}

	// With no user overrides the effective disabled set is exactly the
	// preset's own.
	if len(cfg.Disabled) != len(cfg.PresetDisabled) {
		t.Errorf("got %d disabled entries, want the preset's %d", len(cfg.Disabled), len(cfg.PresetDisabled))
	}
}

func TestResolve_ValidUserConfig(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	uc := &UserConfig{
		Preset:           "full",
		Theme:            "catppuccin-block",
		Style:            "nerd-font",
		DisabledSegments: []string{"speed"},
	}

	cfg := Resolve(uc)

	if cfg.Preset != "full" {
		t.Errorf("got preset %q, want %q", cfg.Preset, "full")
	}
	if cfg.Style != "nerd-font" {
		t.Errorf("got style %q, want %q", cfg.Style, "nerd-font")
	}

	// Full preset has 6 lines.
	if len(cfg.Lines) != 6 {
		t.Errorf("got %d lines, want 6", len(cfg.Lines))
	}

	// Disabled should contain "speed" from user.
	if !cfg.Disabled["speed"] {
		t.Error("expected 'speed' in Disabled")
	}

	// Theme colors populated.
	if len(cfg.ThemeColors) == 0 {
		t.Error("expected non-empty ThemeColors")
	}
}

func TestResolve_SnapshotFlag(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	tests := []struct {
		name string
		uc   *UserConfig
		want bool
	}{
		{"default off", &UserConfig{}, false},
		{"enabled", &UserConfig{Snapshot: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Resolve(tt.uc)
			if cfg.Snapshot != tt.want {
				t.Errorf("cfg.Snapshot = %v, want %v", cfg.Snapshot, tt.want)
			}
		})
	}
}

func TestResolve_PresetDisabledMergesWithUserDisabled(t *testing.T) {
	// Minimal preset has default disabled entries.
	uc := &UserConfig{
		Preset:           "minimal",
		DisabledSegments: []string{"context.length", "extra.nonexistent"},
	}

	cfg := Resolve(uc)

	// Should have all preset disabled entries.
	presetDisabled := []string{"git.changes", "git.insertions", "git.deletions", "git.worktree", "context.length", "context.pct"}
	for _, s := range presetDisabled {
		if !cfg.Disabled[s] {
			t.Errorf("expected %q in Disabled from preset", s)
		}
	}

	// User's extra non-existent segment should be silently included.
	if !cfg.Disabled["extra.nonexistent"] {
		t.Error("expected 'extra.nonexistent' in Disabled from user")
	}

	// context.length appears in both preset and user — should still be true (union).
	if !cfg.Disabled["context.length"] {
		t.Error("expected 'context.length' in Disabled (present in both preset and user)")
	}
}

// Each preset's row count is a design decision worth pinning. Which children
// it switches off is not — that is tuning, and TestRegistryInvariants in
// internal/pipeline already proves every disabled key names something real.
func TestResolve_DifferentPresets(t *testing.T) {
	tests := []struct {
		preset    string
		wantLines int
	}{
		{"minimal", 1},
		{"standard", 3},
		{"full", 6},
		{"dev", 5},
	}

	for _, tt := range tests {
		t.Run(tt.preset, func(t *testing.T) {
			cfg := Resolve(&UserConfig{Preset: tt.preset})
			if len(cfg.Lines) != tt.wantLines {
				t.Errorf("got %d lines, want %d", len(cfg.Lines), tt.wantLines)
			}
			for key := range cfg.PresetDisabled {
				if !cfg.Disabled[key] {
					t.Errorf("preset disabled %q but it is missing from the effective set", key)
				}
			}
		})
	}
}

func TestResolve_NonexistentDisabledSegmentSilentlyIgnored(t *testing.T) {
	uc := &UserConfig{
		DisabledSegments: []string{"nonexistent.group", "also.fake"},
	}

	cfg := Resolve(uc)

	// Non-existent segments are just passed through into the disabled map.
	if !cfg.Disabled["nonexistent.group"] {
		t.Error("expected 'nonexistent.group' in Disabled")
	}
	if !cfg.Disabled["also.fake"] {
		t.Error("expected 'also.fake' in Disabled")
	}
}

func TestLoadPreset_AllPresets(t *testing.T) {
	for _, name := range []string{"minimal", "standard", "full", "dev"} {
		t.Run(name, func(t *testing.T) {
			pc, err := LoadPreset(name)
			if err != nil {
				t.Fatalf("unexpected error loading preset %q: %v", name, err)
			}
			if len(pc.Lines) == 0 {
				t.Error("lines should not be empty")
			}
			// Verify lines contain only non-empty group names.
			for i, line := range pc.Lines {
				if len(line) == 0 {
					t.Errorf("line %d is empty", i)
				}
				for j, group := range line {
					if group == "" {
						t.Errorf("line %d, element %d is empty string", i, j)
					}
				}
			}
		})
	}
}

func TestLoadPreset_Unknown(t *testing.T) {
	_, err := LoadPreset("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown preset, got nil")
	}
}

// Which groups a theme must colour is derived from the segment registry by
// TestRegistryInvariants in internal/pipeline, which can see both packages.
// This one only checks the properties a theme has on its own.
func TestLoadTheme_AllThemes(t *testing.T) {
	for _, name := range ListThemes() {
		t.Run(name, func(t *testing.T) {
			theme, err := LoadTheme(name)
			if err != nil {
				t.Fatalf("LoadTheme(%q): %v", name, err)
			}
			if len(theme.Colors) == 0 {
				t.Fatal("theme defines no colours")
			}
			for group, c := range theme.Colors {
				if c.Fg == "" {
					t.Errorf("group %q has no foreground", group)
				}
				if theme.Variant == "block" && c.Bg == "" {
					t.Errorf("group %q has no background in a block theme", group)
				}
				if theme.Variant != "block" && c.Bg != "" {
					t.Errorf("group %q sets a background in a non-block theme", group)
				}
			}
		})
	}
}

func TestLoadTheme_Unknown(t *testing.T) {
	_, err := LoadTheme("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown theme, got nil")
	}
}

func TestResolve_FallbackOnMissingTheme(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	uc := &UserConfig{
		Theme: "nonexistent-theme",
	}
	cfg := Resolve(uc)
	if cfg.Theme != defaultTheme {
		t.Errorf("got theme %q after fallback, want %q", cfg.Theme, defaultTheme)
	}
	if len(cfg.ThemeColors) == 0 {
		t.Error("expected non-empty ThemeColors after fallback")
	}
}

func TestListThemes(t *testing.T) {
	names := ListThemes()
	if len(names) < 15 {
		t.Errorf("expected at least 15 themes, got %d: %v", len(names), names)
	}
}

func TestSegmentColor_UnmarshalJSON_String(t *testing.T) {
	var c SegmentColor
	if err := c.UnmarshalJSON([]byte(`"#ff0000"`)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Fg != "#ff0000" {
		t.Errorf("got fg %q, want %q", c.Fg, "#ff0000")
	}
	if c.Bg != "" {
		t.Errorf("got bg %q, want empty", c.Bg)
	}
}

func TestSegmentColor_UnmarshalJSON_Object(t *testing.T) {
	var c SegmentColor
	if err := c.UnmarshalJSON([]byte(`{"fg": "#282c34", "bg": "#c678dd"}`)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Fg != "#282c34" {
		t.Errorf("got fg %q, want %q", c.Fg, "#282c34")
	}
	if c.Bg != "#c678dd" {
		t.Errorf("got bg %q, want %q", c.Bg, "#c678dd")
	}
}

func TestSegmentColor_MarshalJSON_FgOnly(t *testing.T) {
	c := SegmentColor{Fg: "red"}
	data, err := c.MarshalJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != `"red"` {
		t.Errorf("got %s, want %q", data, `"red"`)
	}
}

func TestSegmentColor_MarshalJSON_WithBg(t *testing.T) {
	c := SegmentColor{Fg: "#282c34", Bg: "#c678dd"}
	data, err := c.MarshalJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should be object form.
	var m map[string]string
	if err := gojson.Unmarshal(data, &m); err != nil {
		t.Fatalf("should be valid JSON object: %v", err)
	}
	if m["fg"] != "#282c34" || m["bg"] != "#c678dd" {
		t.Errorf("got %s, want fg=#282c34 bg=#c678dd", data)
	}
}

func TestSave_WritesUserConfigOnly(t *testing.T) {
	// Use a temp dir to avoid writing to real config location.
	tmpDir := t.TempDir()

	uc := &UserConfig{
		Preset:           "full",
		Theme:            "catppuccin-block",
		Style:            "nerd-font",
		DisabledSegments: []string{"speed", "env"},
	}

	path := filepath.Join(tmpDir, "config.json")
	err := saveToPath(uc, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Read back the file.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("unexpected error reading file: %v", err)
	}

	// Parse as raw JSON to check top-level keys.
	var raw map[string]gojson.RawMessage
	if err := gojson.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unexpected error parsing JSON: %v", err)
	}

	// Should have exactly 4 top-level keys.
	expectedKeys := []string{"preset", "theme", "style", "disabled_segments"}
	if len(raw) != len(expectedKeys) {
		t.Errorf("got %d top-level keys, want %d; keys: %v", len(raw), len(expectedKeys), keys(raw))
	}
	for _, k := range expectedKeys {
		if _, ok := raw[k]; !ok {
			t.Errorf("missing expected key %q", k)
		}
	}

	// Verify roundtrip.
	var loaded UserConfig
	if err := gojson.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if loaded.Preset != uc.Preset {
		t.Errorf("got preset %q, want %q", loaded.Preset, uc.Preset)
	}
	if loaded.Theme != uc.Theme {
		t.Errorf("got theme %q, want %q", loaded.Theme, uc.Theme)
	}
	if loaded.Style != uc.Style {
		t.Errorf("got style %q, want %q", loaded.Style, uc.Style)
	}
	if len(loaded.DisabledSegments) != 2 {
		t.Errorf("got %d disabled_segments, want 2", len(loaded.DisabledSegments))
	}
}

func TestSaveAndLoad_Roundtrip(t *testing.T) {
	tmpDir := t.TempDir()

	uc := &UserConfig{
		Preset:           "dev",
		Theme:            "gruvbox-block",
		Style:            "nerd-font",
		DisabledSegments: []string{"activity", "diff"},
	}

	path := filepath.Join(tmpDir, "config.json")

	// Save.
	if err := saveToPath(uc, path); err != nil {
		t.Fatalf("save error: %v", err)
	}

	// Load back.
	loaded, err := loadUserConfigFromPath(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}

	// Verify all fields.
	if loaded.Preset != uc.Preset {
		t.Errorf("preset: got %q, want %q", loaded.Preset, uc.Preset)
	}
	if loaded.Theme != uc.Theme {
		t.Errorf("theme: got %q, want %q", loaded.Theme, uc.Theme)
	}
	if loaded.Style != uc.Style {
		t.Errorf("style: got %q, want %q", loaded.Style, uc.Style)
	}
	if len(loaded.DisabledSegments) != len(uc.DisabledSegments) {
		t.Errorf("disabled_segments length: got %d, want %d", len(loaded.DisabledSegments), len(uc.DisabledSegments))
	}
	for i, s := range uc.DisabledSegments {
		if i < len(loaded.DisabledSegments) && loaded.DisabledSegments[i] != s {
			t.Errorf("disabled_segments[%d]: got %q, want %q", i, loaded.DisabledSegments[i], s)
		}
	}
	// Resolve from loaded UserConfig and verify runtime config.
	cfg := Resolve(loaded)
	if cfg.Preset != "dev" {
		t.Errorf("resolved preset: got %q, want %q", cfg.Preset, "dev")
	}
	if !cfg.Disabled["activity"] {
		t.Error("expected 'activity' in Disabled after roundtrip")
	}
	if !cfg.Disabled["diff"] {
		t.Error("expected 'diff' in Disabled after roundtrip")
	}
}

// --- Helper functions for testing ---

// saveToPath writes a UserConfig to a specific path (for testing without touching real config dir).
func saveToPath(uc *UserConfig, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := gojson.MarshalIndent(uc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	return os.Rename(tmp, path)
}

// loadUserConfigFromPath loads a UserConfig from a specific path (for testing).
func loadUserConfigFromPath(path string) (*UserConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var uc UserConfig
	if err := gojson.Unmarshal(data, &uc); err != nil {
		return nil, err
	}
	return &uc, nil
}

// keys returns the keys of a map for diagnostic output.
func keys(m map[string]gojson.RawMessage) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}

func TestResolve_DowngradesBlockThemeWhenNoTruecolor(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")

	uc := &UserConfig{Theme: "catppuccin-block"}
	cfg := Resolve(uc)
	if cfg.Theme != "catppuccin" {
		t.Errorf("got theme %q, want %q (downgraded)", cfg.Theme, "catppuccin")
	}
	if !cfg.SeparatorSet {
		t.Error("expected SeparatorSet=true from non-block theme")
	}
}

func TestResolve_KeepsBlockThemeWhenTruecolor(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")

	uc := &UserConfig{Theme: "catppuccin-block"}
	cfg := Resolve(uc)
	if cfg.Theme != "catppuccin-block" {
		t.Errorf("got theme %q, want %q (kept)", cfg.Theme, "catppuccin-block")
	}
}

// Every block theme must have a non-block counterpart to downgrade to on a
// terminal without truecolor, or its users are left staring at near-black
// blocks. This walks the whole set rather than naming one theme.
func TestResolve_EveryBlockThemeDowngrades(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")

	for _, name := range ListThemes() {
		plain, found := strings.CutSuffix(name, "-block")
		if !found {
			continue
		}
		t.Run(name, func(t *testing.T) {
			cfg := Resolve(&UserConfig{Theme: name})
			if cfg.Theme != plain {
				t.Errorf("theme %q downgraded to %q, want %q", name, cfg.Theme, plain)
			}
			for group, c := range cfg.ThemeColors {
				if c.Bg != "" {
					t.Errorf("downgraded theme still sets a background for %q: %q", group, c.Bg)
				}
			}
		})
	}
}

// A block variant inherits every foreground from its base and adds only
// backgrounds, so the two must agree on foregrounds group for group.
func TestLoadTheme_BlockInheritsBaseForegrounds(t *testing.T) {
	for _, name := range ListThemes() {
		plain, found := strings.CutSuffix(name, "-block")
		if !found {
			continue
		}
		t.Run(name, func(t *testing.T) {
			block, err := LoadTheme(name)
			if err != nil {
				t.Fatalf("LoadTheme(%q): %v", name, err)
			}
			base, err := LoadTheme(plain)
			if err != nil {
				t.Fatalf("LoadTheme(%q): %v", plain, err)
			}
			if len(block.Colors) != len(base.Colors) {
				t.Fatalf("%q defines %d groups, base %q defines %d", name, len(block.Colors), plain, len(base.Colors))
			}
			for group, bc := range base.Colors {
				got := block.Colors[group]
				if got.Fg != bc.Fg {
					t.Errorf("group %q: block fg %q, base fg %q", group, got.Fg, bc.Fg)
				}
				if got.Bg == "" {
					t.Errorf("group %q: block variant has no background", group)
				}
			}
		})
	}
}

func TestResolve_NonBlockThemeUnaffected(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")

	uc := &UserConfig{Theme: "catppuccin"}
	cfg := Resolve(uc)
	if cfg.Theme != "catppuccin" {
		t.Errorf("got theme %q, want %q (unchanged)", cfg.Theme, "catppuccin")
	}
}
