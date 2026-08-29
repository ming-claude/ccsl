package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/segment"
)

// segmentRow is a flat list item: either a group header or a child.
type segmentRow struct {
	group string // group name
	child string // empty for group rows
}

func (r segmentRow) key() string {
	if r.child == "" {
		return r.group
	}
	return r.group + "." + r.child
}

// rowState is why a row shows the state it shows. A preset-disabled row is off
// for a reason the user cannot toggle away here, so it is worth naming.
type rowState int

const (
	rowEnabled rowState = iota
	rowUserDisabled
	rowPresetDisabled
)

type segmentsView struct {
	rows    []segmentRow
	cursor  int
	cfg     *config.Config
	userCfg *config.UserConfig
	scroll  int // top visible row for scrolling
}

func newSegmentsView(cfg *config.Config, userCfg *config.UserConfig) *segmentsView {
	v := &segmentsView{cfg: cfg, userCfg: userCfg}
	v.buildRows()
	return v
}

// buildRows lists the configured groups and their children in layout order.
// The children come from the registry, which declares them as data: a second
// list here would drift the moment a group gains one.
func (v *segmentsView) buildRows() {
	registry := segment.DefaultRegistry()
	v.rows = nil
	seen := make(map[string]bool)

	for _, line := range v.cfg.Lines {
		for _, name := range line {
			if seen[name] {
				continue
			}
			seen[name] = true
			g := registry.Get(name)
			if g == nil {
				// A layout can name a group that no longer exists; it renders
				// nothing, so there is nothing here to switch either.
				continue
			}
			v.rows = append(v.rows, segmentRow{group: name})

			// A group with one child is already switched by its own row.
			children := g.Children()
			if len(children) < 2 {
				continue
			}
			for _, c := range children {
				v.rows = append(v.rows, segmentRow{group: name, child: c.Key})
			}
		}
	}
}

// state reports the effective state of a key. cfg.Disabled is the preset's
// defaults unioned with the user's list, so the preset half is checked first
// to tell the two apart.
func (v *segmentsView) state(key string) rowState {
	switch {
	case v.cfg.PresetDisabled[key]:
		return rowPresetDisabled
	case v.cfg.Disabled[key]:
		return rowUserDisabled
	default:
		return rowEnabled
	}
}

// toggle adds or removes a key from userCfg.DisabledSegments.
func (v *segmentsView) toggle(key string) {
	for i, s := range v.userCfg.DisabledSegments {
		if s == key {
			// Remove it.
			v.userCfg.DisabledSegments = append(
				v.userCfg.DisabledSegments[:i],
				v.userCfg.DisabledSegments[i+1:]...,
			)
			return
		}
	}
	// Not found — add it.
	v.userCfg.DisabledSegments = append(v.userCfg.DisabledSegments, key)
}

func (v *segmentsView) Title() string { return "Segments" }

func (v *segmentsView) HelpKeys() string {
	return "j/k: navigate | Enter/Space: toggle | Esc: back | q: quit"
}

func (v *segmentsView) Update(msg tea.Msg) (View, tea.Cmd, ViewAction) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			if v.cursor < len(v.rows)-1 {
				v.cursor++
			}
		case "k", "up":
			if v.cursor > 0 {
				v.cursor--
			}
		case "enter", " ":
			if v.cursor >= len(v.rows) {
				return v, nil, ViewNone
			}
			key := v.rows[v.cursor].key()
			if v.state(key) == rowPresetDisabled {
				// The preset holds this one off. Adding it to the user's list
				// would move the mark and change nothing that renders.
				return v, nil, ViewNone
			}
			v.toggle(key)
			// Re-resolve so the preview and the marks below it agree.
			*v.cfg = *config.Resolve(v.userCfg)
			return v, nil, ViewDirty
		case "esc":
			return v, nil, ViewPop
		case "q", "Q":
			return v, nil, ViewQuit
		}
	}
	return v, nil, ViewNone
}

func (v *segmentsView) View(ctx ViewContext) string {
	var b strings.Builder

	b.WriteString(previewBox(v.cfg, ctx.Width, 6))
	b.WriteString("\n\n")

	// Styles.
	groupStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	childStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	disabledStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	checkOn := lipgloss.NewStyle().Foreground(lipgloss.Color("114")).Render("✓")
	checkOff := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("✗")
	cursorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))

	// Reserve the preview box (~8 lines), the two newlines, and the legend.
	listHeight := ctx.Height - 10
	if v.hasPresetDisabled() {
		listHeight--
	}
	if listHeight < 5 {
		listHeight = 5
	}

	// Adjust scroll to keep cursor visible.
	if v.cursor < v.scroll {
		v.scroll = v.cursor
	}
	if v.cursor >= v.scroll+listHeight {
		v.scroll = v.cursor - listHeight + 1
	}

	end := v.scroll + listHeight
	if end > len(v.rows) {
		end = len(v.rows)
	}

	for i := v.scroll; i < end; i++ {
		row := v.rows[i]
		state := v.state(row.key())

		cursor := "  "
		if i == v.cursor {
			cursor = cursorStyle.Render("▶ ")
		}

		check := checkOn
		note := ""
		if state != rowEnabled {
			check = checkOff
		}
		if state == rowPresetDisabled {
			note = disabledStyle.Render("  (preset)")
		}

		if row.child == "" {
			label := groupStyle.Render(row.group)
			if state != rowEnabled {
				label = disabledStyle.Render(row.group)
			}
			fmt.Fprintf(&b, "  %s%s %s%s\n", cursor, check, label, note)
			continue
		}

		// Child row (indented).
		label := childStyle.Render(row.child)
		if state != rowEnabled {
			label = disabledStyle.Render(row.child)
		}
		fmt.Fprintf(&b, "  %s  %s %s%s\n", cursor, check, label, note)
	}

	if v.hasPresetDisabled() {
		legend := fmt.Sprintf("  (preset) — switched off by the %q preset; pick another preset to get it back", v.cfg.Preset)
		b.WriteString(disabledStyle.Render(legend) + "\n")
	}

	return b.String()
}

func (v *segmentsView) hasPresetDisabled() bool {
	for _, row := range v.rows {
		if v.cfg.PresetDisabled[row.key()] {
			return true
		}
	}
	return false
}
