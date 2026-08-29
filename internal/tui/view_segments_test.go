package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/segment"
)

func enter() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyEnter} }

// The list of children belongs to the registry. A copy kept here would show a
// group's children as they were on the day someone last remembered this file.
func TestSegmentsView_RowsComeFromTheRegistry(t *testing.T) {
	cfg := &config.Config{Lines: [][]string{{"git", "clock"}}}
	v := newSegmentsView(cfg, &config.UserConfig{})

	want := []string{"git"}
	for _, c := range segment.DefaultRegistry().Get("git").Children() {
		want = append(want, "git."+c.Key)
	}
	// clock has a single child, so its group row is the only switch it needs.
	want = append(want, "clock")

	if len(v.rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(v.rows), len(want))
	}
	for i, key := range want {
		if got := v.rows[i].key(); got != key {
			t.Errorf("row %d = %q, want %q", i, got, key)
		}
	}
}

func TestSegmentsView_SkipsUnregisteredGroups(t *testing.T) {
	cfg := &config.Config{Lines: [][]string{{"not-a-group", "clock"}}}
	v := newSegmentsView(cfg, &config.UserConfig{})

	if len(v.rows) != 1 || v.rows[0].key() != "clock" {
		t.Fatalf("rows = %v, want only clock", v.rows)
	}
}

// The preview above the list honours the merged disabled set, so the list has
// to as well — otherwise one screen makes two contradictory claims.
func TestSegmentsView_PresetDisabledShowsAsDisabled(t *testing.T) {
	uc := &config.UserConfig{Preset: "minimal"}
	cfg := config.Resolve(uc)
	v := newSegmentsView(cfg, uc)

	if got := v.state("git.changes"); got != rowPresetDisabled {
		t.Errorf("state(git.changes) = %v, want rowPresetDisabled", got)
	}
	if got := v.state("git.branch"); got != rowEnabled {
		t.Errorf("state(git.branch) = %v, want rowEnabled", got)
	}
	if !v.hasPresetDisabled() {
		t.Error("hasPresetDisabled = false, but the minimal preset switches children off")
	}
}

func TestSegmentsView_TogglingPresetDisabledChangesNothing(t *testing.T) {
	uc := &config.UserConfig{Preset: "minimal"}
	cfg := config.Resolve(uc)
	v := newSegmentsView(cfg, uc)

	for i, row := range v.rows {
		if row.key() == "git.changes" {
			v.cursor = i
		}
	}

	if _, _, action := v.Update(enter()); action != ViewNone {
		t.Errorf("action = %v, want ViewNone: the preset holds this child off", action)
	}
	if len(uc.DisabledSegments) != 0 {
		t.Errorf("DisabledSegments = %v, want empty", uc.DisabledSegments)
	}
	if got := v.state("git.changes"); got != rowPresetDisabled {
		t.Errorf("state(git.changes) = %v, want rowPresetDisabled", got)
	}
}

func TestSegmentsView_ToggleUpdatesUserConfigAndResolvedConfig(t *testing.T) {
	uc := &config.UserConfig{Preset: "minimal"}
	cfg := config.Resolve(uc)
	v := newSegmentsView(cfg, uc)

	for i, row := range v.rows {
		if row.key() == "git.branch" {
			v.cursor = i
		}
	}

	if _, _, action := v.Update(enter()); action != ViewDirty {
		t.Fatalf("action = %v, want ViewDirty", action)
	}
	if len(uc.DisabledSegments) != 1 || uc.DisabledSegments[0] != "git.branch" {
		t.Fatalf("DisabledSegments = %v, want [git.branch]", uc.DisabledSegments)
	}
	if !cfg.Disabled["git.branch"] {
		t.Error("the resolved config was not refreshed; the preview would disagree with the list")
	}
	if got := v.state("git.branch"); got != rowUserDisabled {
		t.Errorf("state(git.branch) = %v, want rowUserDisabled", got)
	}

	// Toggling back removes the entry rather than leaving a redundant one.
	if _, _, action := v.Update(enter()); action != ViewDirty {
		t.Fatalf("action = %v, want ViewDirty", action)
	}
	if len(uc.DisabledSegments) != 0 {
		t.Errorf("DisabledSegments = %v, want empty", uc.DisabledSegments)
	}
	if cfg.Disabled["git.branch"] {
		t.Error("git.branch is still disabled in the resolved config")
	}
}
