package pipeline

import (
	"strings"
	"testing"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/segment"
	_ "github.com/ming-claude/ccsl/internal/style" // registers the icon resolver
)

// Adding a segment group means touching several files that cannot see each
// other: the registry, the icon table, every theme, and the presets. These
// tests derive what is required from the registry, so a group that is
// registered but not finished fails here instead of rendering as a broken,
// unstyled block at runtime.
//
// This lives in internal/pipeline because it is the only package that already
// imports the registry, the style table and the theme loader together.

func TestRegistryInvariants_EveryGroupHasAnIcon(t *testing.T) {
	modes := []segment.StyleMode{segment.StylePlain, segment.StyleNerdFont, segment.StylePowerline}
	for _, g := range segment.DefaultRegistry().All() {
		for _, mode := range modes {
			if g.DefaultIcon(mode) == "" {
				t.Errorf("group %q has no icon for style %q; add it to internal/style/style.go", g.Name(), mode)
			}
		}
	}
}

func TestRegistryInvariants_EveryThemeColorsEveryGroup(t *testing.T) {
	groups := segment.DefaultRegistry().Names()
	for _, themeName := range config.ListThemes() {
		theme, err := config.LoadTheme(themeName)
		if err != nil {
			t.Errorf("LoadTheme(%q): %v", themeName, err)
			continue
		}
		for _, name := range groups {
			c, ok := theme.Colors[name]
			if !ok || c.Fg == "" {
				t.Errorf("theme %q has no colour for group %q; add it to themes/%s.json", themeName, name, themeName)
			}
		}
		// A theme that colours a group nobody registers is a leftover.
		for name := range theme.Colors {
			if segment.DefaultRegistry().Get(name) == nil {
				t.Errorf("theme %q colours %q, which is not a registered group", themeName, name)
			}
		}
	}
}

func TestRegistryInvariants_PresetsReferenceRealGroups(t *testing.T) {
	registry := segment.DefaultRegistry()
	for _, presetName := range []string{"minimal", "standard", "full", "dev"} {
		preset, err := config.LoadPreset(presetName)
		if err != nil {
			t.Errorf("LoadPreset(%q): %v", presetName, err)
			continue
		}
		for i, line := range preset.Lines {
			for _, name := range line {
				if registry.Get(name) == nil {
					t.Errorf("preset %q line %d places %q, which is not a registered group", presetName, i, name)
				}
			}
		}
		// A disabled entry is either a group name or "group.child"; both halves
		// must resolve, or the entry silently does nothing.
		for _, key := range preset.Disabled {
			group, child, hasChild := strings.Cut(key, ".")
			g := registry.Get(group)
			if g == nil {
				t.Errorf("preset %q disables %q, but group %q is not registered", presetName, key, group)
				continue
			}
			if !hasChild {
				continue
			}
			found := false
			for _, c := range g.Children() {
				if c.Key == child {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("preset %q disables %q, but group %q has no child %q", presetName, key, group, child)
			}
		}
	}
}

// The colour a group renders with must be resolvable for every group in every
// theme, including the neutral fallback path, so a new group is never invisible.
func TestRegistryInvariants_ColorForAlwaysResolves(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	cfg := config.Resolve(nil)
	for _, name := range segment.DefaultRegistry().Names() {
		if cfg.ColorFor(name).Fg == "" {
			t.Errorf("ColorFor(%q) resolved to an empty foreground", name)
		}
	}
	if cfg.ColorFor("group-that-does-not-exist").Fg == "" {
		t.Error("ColorFor fell through to an empty colour for an unknown group; the fallback must be usable")
	}
}
