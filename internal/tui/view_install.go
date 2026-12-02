package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/claudedir"
	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/fsatomic"
	"github.com/ming-claude/ccsl/internal/segment"
)

// defaultRefreshSeconds is the interval offered when Claude Code has no
// refreshInterval of its own. Without a timer it re-runs us only on session
// events, so a clock or a countdown stands still for as long as the user is
// reading rather than typing.
const defaultRefreshSeconds = 5

// vimModeChildKey is the child that renders the vim mode. Claude Code has an
// indicator of its own, so a layout carrying this segment wants that one off.
const vimModeChildKey = "vim_mode"

// installOption indexes the switches on this view.
type installOption int

const (
	optRefresh installOption = iota
	optHideVim
	optCount
)

type installView struct {
	binaryPath string
	targetFile string
	command    string
	installed  bool
	err        error
	done       bool

	cursor installOption

	// setRefresh and refreshSecs are the statusLine.refreshInterval offer;
	// clearing it removes the key. hideVim is statusLine.hideVimModeIndicator.
	setRefresh  bool
	refreshSecs int
	hideVim     bool
}

// isInstalled checks whether ccsl is configured as the statusLine command
// in Claude Code's settings.json ($CLAUDE_CONFIG_DIR, default ~/.claude).
func isInstalled() bool {
	target, err := claudedir.SettingsPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return false
	}
	var settings map[string]any
	if gojson.Unmarshal(data, &settings) != nil {
		return false
	}
	sl, ok := settings["statusLine"].(map[string]any)
	if !ok {
		return false
	}
	cmd, ok := sl["command"].(string)
	return ok && filepath.Base(cmd) == "ccsl"
}

func newInstallView(cfg *config.Config) *installView {
	// Detect binary path.
	binPath := "ccsl"
	if p, err := exec.LookPath("ccsl"); err == nil {
		binPath = p
	}

	target, _ := claudedir.SettingsPath() // "" when unresolvable; doInstall refuses

	// Both switches start from what Claude Code already has, so pressing
	// Enter without touching them cannot silently change a setting.
	host := config.ReadHostSettings(target)
	secs := host.RefreshInterval
	if secs < 1 {
		secs = defaultRefreshSeconds
	}

	return &installView{
		binaryPath:  binPath,
		targetFile:  target,
		command:     "ccsl",
		installed:   isInstalled(),
		setRefresh:  true,
		refreshSecs: secs,
		hideVim:     currentHideVimMode(target) || rendersVimMode(cfg),
	}
}

// currentHideVimMode reads statusLine.hideVimModeIndicator as it stands.
func currentHideVimMode(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var settings struct {
		StatusLine struct {
			HideVimModeIndicator bool `json:"hideVimModeIndicator"`
		} `json:"statusLine"`
	}
	if gojson.Unmarshal(data, &settings) != nil {
		return false
	}
	return settings.StatusLine.HideVimModeIndicator
}

// rendersVimMode reports whether the configured layout draws the vim mode
// itself, which is what makes Claude Code's own indicator a duplicate.
func rendersVimMode(cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	registry := segment.DefaultRegistry()
	for _, line := range cfg.Lines {
		for _, name := range line {
			if cfg.Disabled[name] {
				continue
			}
			g := registry.Get(name)
			if g == nil {
				continue
			}
			for _, c := range g.Children() {
				if c.Key == vimModeChildKey && !cfg.Disabled[name+"."+c.Key] {
					return true
				}
			}
		}
	}
	return false
}

func (v *installView) Title() string { return "Install to Claude" }

func (v *installView) HelpKeys() string {
	return "j/k: switch | Space: toggle | +/-: interval | Enter: write settings | Esc: back | q: quit"
}

func (v *installView) Update(msg tea.Msg) (View, tea.Cmd, ViewAction) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			if v.cursor < optCount-1 {
				v.cursor++
			}
		case "k", "up":
			if v.cursor > 0 {
				v.cursor--
			}
		case " ":
			switch v.cursor {
			case optRefresh:
				v.setRefresh = !v.setRefresh
			case optHideVim:
				v.hideVim = !v.hideVim
			}
		case "+", "=", "l", "right":
			if v.cursor == optRefresh {
				v.refreshSecs++
				v.setRefresh = true
			}
		case "-", "_", "h", "left":
			// Claude Code discards anything below one second.
			if v.cursor == optRefresh && v.refreshSecs > 1 {
				v.refreshSecs--
			}
		case "enter":
			v.err = v.doInstall()
			v.done = true
			if v.err == nil {
				v.installed = true
			}
		case "esc":
			return v, nil, ViewPop
		case "q", "Q":
			return v, nil, ViewQuit
		}
	}
	return v, nil, ViewNone
}

// statusLineOpts is the statusLine block this view writes.
type statusLineOpts struct {
	command string
	// refreshInterval in seconds; zero removes the key.
	refreshInterval int
	hideVimMode     bool
}

func (v *installView) options() statusLineOpts {
	opts := statusLineOpts{command: v.command, hideVimMode: v.hideVim}
	if v.setRefresh {
		opts.refreshInterval = v.refreshSecs
	}
	return opts
}

func (v *installView) doInstall() error {
	if v.targetFile == "" {
		return errors.New("cannot resolve Claude Code config directory")
	}

	data, err := os.ReadFile(v.targetFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read settings: %w", err)
	}

	merged, err := applyStatusLine(data, v.options())
	if err != nil {
		return err
	}
	return fsatomic.Write(v.targetFile, merged, 0o644, 0o755)
}

// applyStatusLine merges our keys into the statusLine object of an existing
// settings.json document. Claude Code boots from this file, so everything we
// were not asked to change — other top-level keys, and the statusLine keys we
// do not set, such as padding — is carried across untouched. Values travel as
// raw JSON so that numbers the user wrote are not rewritten through float64.
func applyStatusLine(existing []byte, opts statusLineOpts) ([]byte, error) {
	settings := map[string]gojson.RawMessage{}
	if len(bytes.TrimSpace(existing)) > 0 {
		if err := gojson.Unmarshal(existing, &settings); err != nil {
			return nil, fmt.Errorf("parse settings: %w", err)
		}
	}

	statusLine := map[string]gojson.RawMessage{}
	if raw, ok := settings["statusLine"]; ok {
		// A statusLine that is not an object holds nothing worth keeping;
		// Claude Code ignores it as it stands.
		if err := gojson.Unmarshal(raw, &statusLine); err != nil || statusLine == nil {
			statusLine = map[string]gojson.RawMessage{}
		}
	}

	command, err := gojson.Marshal(opts.command)
	if err != nil {
		return nil, fmt.Errorf("encode command: %w", err)
	}
	statusLine["type"] = gojson.RawMessage(`"command"`)
	statusLine["command"] = command

	if opts.refreshInterval > 0 {
		statusLine["refreshInterval"] = gojson.RawMessage(strconv.Itoa(opts.refreshInterval))
	} else {
		delete(statusLine, "refreshInterval")
	}

	// The key is written only to switch the host's indicator off, or to switch
	// one back on that we had switched off before.
	if opts.hideVimMode {
		statusLine["hideVimModeIndicator"] = gojson.RawMessage("true")
	} else if _, ok := statusLine["hideVimModeIndicator"]; ok {
		statusLine["hideVimModeIndicator"] = gojson.RawMessage("false")
	}

	block, err := gojson.Marshal(statusLine)
	if err != nil {
		return nil, fmt.Errorf("encode statusLine: %w", err)
	}
	settings["statusLine"] = block

	out, err := gojson.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	return append(out, '\n'), nil
}

func (v *installView) View(_ ViewContext) string {
	var b strings.Builder
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	successStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	cursorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))

	fmt.Fprintf(&b, "\n  %s  %s\n", dimStyle.Render("Binary path:"), valStyle.Render(v.binaryPath))
	fmt.Fprintf(&b, "  %s  %s\n", dimStyle.Render("Target file:"), valStyle.Render(v.targetFile))
	fmt.Fprintf(&b, "  %s      %s\n", dimStyle.Render("Command:"), valStyle.Render(v.command))
	b.WriteByte('\n')

	row := func(opt installOption, on bool, label, note string) {
		cursor := "  "
		if v.cursor == opt {
			cursor = cursorStyle.Render("▶ ")
		}
		mark := "[ ]"
		if on {
			mark = "[x]"
		}
		fmt.Fprintf(&b, "  %s%s %s  %s\n", cursor, mark, valStyle.Render(label), dimStyle.Render(note))
	}

	refreshLabel := "refreshInterval  (unset)"
	if v.setRefresh {
		refreshLabel = fmt.Sprintf("refreshInterval  %ds", v.refreshSecs)
	}
	row(optRefresh, v.setRefresh, refreshLabel, "re-run us on a timer, so time-based segments keep moving")
	row(optHideVim, v.hideVim, "hideVimModeIndicator", "ccsl draws the vim mode itself")
	b.WriteByte('\n')

	switch {
	case v.done && v.err != nil:
		fmt.Fprintf(&b, "  %s %s\n", errStyle.Render("✗ Error:"), errStyle.Render(v.err.Error()))
	case v.done:
		fmt.Fprintf(&b, "  %s\n", successStyle.Render("✓ Written to settings.json"))
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render("Your other settings were left as they were."))
	case v.installed:
		fmt.Fprintf(&b, "  %s\n", successStyle.Render("✓ Already installed"))
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render("Press Enter to write the switches above."))
	default:
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render("Press Enter to install; only the statusLine block is touched."))
	}

	return b.String()
}
