package tui

import (
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/render"
	_ "github.com/ming-claude/ccsl/internal/style" // register icons
)

// buildTestConfig resolves a configuration the same way the binary does, so
// these tests cannot pass against a merge that only exists in the test file.
func buildTestConfig(t *testing.T, presetName, themeName string) *config.Config {
	t.Helper()
	// Resolve downgrades a block theme on a terminal that cannot paint one,
	// and these tests are about the themes as they are written.
	t.Setenv("COLORTERM", "truecolor")
	return config.Resolve(&config.UserConfig{
		Preset: presetName,
		Theme:  themeName,
		Style:  "nerd-font",
	})
}

func TestBuildPreview_LineCount(t *testing.T) {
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
			cfg := buildTestConfig(t, tt.preset, "catppuccin-block")
			lines := buildPreview(cfg, 120)
			if len(lines) != tt.wantLines {
				t.Errorf("expected %d lines, got %d", tt.wantLines, len(lines))
			}
			for i, line := range lines {
				if line == "" {
					t.Errorf("line %d is empty", i)
				}
			}
		})
	}
}

func TestBuildPreview_ContainsANSI(t *testing.T) {
	cfg := buildTestConfig(t, "standard", "catppuccin-block")
	lines := buildPreview(cfg, 120)
	for i, line := range lines {
		if !strings.Contains(line, "\x1b[") {
			t.Errorf("line %d has no ANSI codes: %q", i, line)
		}
	}
}

func TestBuildPreview_DisabledGroup(t *testing.T) {
	cfg := buildTestConfig(t, "standard", "catppuccin-block")
	// Disable all groups on line 1 except model.
	cfg.Disabled["cwd"] = true
	cfg.Disabled["git"] = true

	lines := buildPreview(cfg, 120)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}

	// Line 0 should still have model content.
	stripped := render.StripANSI(lines[0])
	if stripped == "" {
		t.Error("line 0 should have model content")
	}
}

func TestBuildPreview_AllGroupsDisabled(t *testing.T) {
	cfg := buildTestConfig(t, "minimal", "catppuccin-block")
	// Disable all groups in the minimal preset.
	for _, line := range cfg.Lines {
		for _, group := range line {
			cfg.Disabled[group] = true
		}
	}
	lines := buildPreview(cfg, 120)
	// RenderAllLines returns one entry per line even if empty.
	for _, line := range lines {
		if render.StripANSI(line) != "" {
			t.Errorf("expected empty line, got %q", render.StripANSI(line))
		}
	}
}

func TestBuildPreview_TokensFormat(t *testing.T) {
	cfg := buildTestConfig(t, "standard", "catppuccin-block")

	lines := buildPreview(cfg, 200)

	// Find the line containing tokens data (line 1 in standard: context, tokens, cost).
	if len(lines) < 2 {
		t.Fatal("expected at least 2 lines")
	}
	tokensLine := render.StripANSI(lines[1])

	// Real pipeline uses ↓ ↑ ♻ markers from TokensGroup.Render().
	if !strings.Contains(tokensLine, "↓") {
		t.Errorf("tokens line should contain ↓ marker, got: %s", tokensLine)
	}
	if !strings.Contains(tokensLine, "↑") {
		t.Errorf("tokens line should contain ↑ marker, got: %s", tokensLine)
	}
	if !strings.Contains(tokensLine, "♻") {
		t.Errorf("tokens line should contain ♻ marker, got: %s", tokensLine)
	}
}

func TestBuildPreview_NonBlockTheme(t *testing.T) {
	cfg := buildTestConfig(t, "standard", "catppuccin")
	lines := buildPreview(cfg, 120)
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d", len(lines))
	}
	// Non-block theme uses │ separator.
	for _, line := range lines {
		stripped := render.StripANSI(line)
		if !strings.Contains(stripped, "│") {
			t.Errorf("non-block theme should use │ separator, got: %s", stripped)
		}
	}
}

func TestBuildPreview_EmptyLines(t *testing.T) {
	cfg := &config.Config{
		Style: "nerd-font",
		Lines: nil,
	}
	lines := buildPreview(cfg, 120)
	if lines != nil {
		t.Errorf("expected nil for empty lines, got %d lines", len(lines))
	}
}

// A preview built from a bare UserConfig would show the theme against the
// default layout — never the one the user is choosing it for.
func TestThemesView_PreviewKeepsTheUsersLayout(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	uc := &config.UserConfig{Preset: "minimal", Theme: "catppuccin-block"}
	cfg := config.Resolve(uc)
	v := newThemesView(cfg, uc)

	preview := v.previewConfig("nord-block")
	if preview.Theme != "nord-block" {
		t.Errorf("preview theme = %q, want nord-block", preview.Theme)
	}
	if preview.Preset != "minimal" {
		t.Errorf("preview preset = %q, want minimal", preview.Preset)
	}
	if len(preview.Lines) != 1 {
		t.Errorf("preview has %d lines, want the minimal preset's 1", len(preview.Lines))
	}
	if !preview.Disabled["git.changes"] {
		t.Error("preview lost the preset's disabled segments")
	}
}

func TestPresetsView_PreviewKeepsTheUsersTheme(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	uc := &config.UserConfig{Preset: "minimal", Theme: "gruvbox", DisabledSegments: []string{"cost"}}
	cfg := config.Resolve(uc)
	v := newPresetsView(cfg, uc)

	preview := v.previewConfig("full")
	if preview.Theme != "gruvbox" {
		t.Errorf("preview theme = %q, want gruvbox", preview.Theme)
	}
	if len(preview.Lines) != 6 {
		t.Errorf("preview has %d lines, want the full preset's 6", len(preview.Lines))
	}
	if !preview.Disabled["cost"] {
		t.Error("preview lost the user's own disabled segments")
	}
}
