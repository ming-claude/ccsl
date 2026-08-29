package cmd

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/tui"
)

// RunConfig launches the TUI configuration interface.
func RunConfig() error {
	cfg, userCfg := config.LoadWithUserConfig()
	p := tea.NewProgram(tui.NewModel(cfg, userCfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
