package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ming-claude/ccsl/internal/config"
)

// presetNames lists the presets embedded in the binary, in the order they are
// offered.
var presetNames = []string{"minimal", "standard", "full", "dev"}

// presetFlavour is the one-line character of each preset. What it is made of —
// how many rows, how many groups — is read from the preset itself, so the list
// cannot describe a layout the file no longer has.
var presetFlavour = map[string]string{
	"minimal":  "the essentials, nothing else",
	"standard": "everyday layout",
	"full":     "every group the registry has",
	"dev":      "usage, churn and live activity",
}

type presetItem struct {
	name string
	desc string
}

type presetsView struct {
	items   []presetItem
	cursor  int
	active  string
	cfg     *config.Config
	userCfg *config.UserConfig
}

func newPresetsView(cfg *config.Config, userCfg *config.UserConfig) *presetsView {
	var items []presetItem
	for _, name := range presetNames {
		preset, err := config.LoadPreset(name)
		if err != nil {
			continue
		}
		rows := "row"
		if len(preset.Lines) != 1 {
			rows = "rows"
		}
		items = append(items, presetItem{
			name: name,
			desc: fmt.Sprintf("%d %s — %s", len(preset.Lines), rows, presetFlavour[name]),
		})
	}

	active := userCfg.Preset
	if active == "" {
		active = cfg.Preset
	}

	return &presetsView{
		items:   items,
		cursor:  0,
		active:  active,
		cfg:     cfg,
		userCfg: userCfg,
	}
}

func (v *presetsView) Title() string { return "Use Presets" }

func (v *presetsView) HelpKeys() string {
	return "j/k: navigate | Enter: apply preset | Esc: back | q: quit"
}

func (v *presetsView) Update(msg tea.Msg) (View, tea.Cmd, ViewAction) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			if v.cursor < len(v.items)-1 {
				v.cursor++
			}
		case "k", "up":
			if v.cursor > 0 {
				v.cursor--
			}
		case "enter":
			if v.cursor >= len(v.items) {
				return v, nil, ViewNone
			}
			v.userCfg.Preset = v.items[v.cursor].name
			*v.cfg = *config.Resolve(v.userCfg)
			v.active = v.userCfg.Preset
			return v, nil, ViewDirty
		case "esc":
			return v, nil, ViewPop
		case "q", "Q":
			return v, nil, ViewQuit
		}
	}
	return v, nil, ViewNone
}

func (v *presetsView) View(ctx ViewContext) string {
	var b strings.Builder

	// Preview (uses currently highlighted preset for preview).
	if v.cursor < len(v.items) {
		b.WriteString(previewBox(v.previewConfig(v.items[v.cursor].name), ctx.Width, 6))
	}
	b.WriteString("\n\n")

	// Preset list.
	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	activeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	cursorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))

	for i, p := range v.items {
		cursor := "  "
		if i == v.cursor {
			cursor = cursorStyle.Render("▶ ")
		}
		active := ""
		if p.name == v.active {
			active = activeStyle.Render(" (active)")
		}
		fmt.Fprintf(&b, "  %s%s %s%s\n",
			cursor,
			labelStyle.Render(p.name),
			descStyle.Render("— "+p.desc),
			active,
		)
	}

	// A hand-written layout outranks the preset's, so say so rather than let
	// the preview look broken when picking one changes nothing.
	if len(v.userCfg.Lines) > 0 {
		b.WriteString("\n" + descStyle.Render(
			"  config.json sets its own lines; a preset changes only which segments start off.") + "\n")
	}

	return b.String()
}

// previewConfig resolves the user's own configuration with one preset swapped
// in, so the preview shows the preset in the theme they actually run.
func (v *presetsView) previewConfig(presetName string) *config.Config {
	uc := *v.userCfg
	uc.Preset = presetName
	return config.Resolve(&uc)
}
