package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// ViewContext provides terminal dimensions to views for rendering.
type ViewContext struct {
	Width  int
	Height int
}

// ViewAction signals the navigation stack how to respond after a view update.
type ViewAction int

const (
	ViewNone  ViewAction = iota
	ViewPop              // Esc pressed - pop this view from the stack
	ViewDirty            // config was modified - mark dirty
	ViewQuit             // quit the application
)

// View is the interface all TUI views implement. A view that edits the
// configuration holds the one *config.Config the model owns, so that what it
// shows and what it resolves can never be two different configurations.
type View interface {
	Update(msg tea.Msg) (View, tea.Cmd, ViewAction)
	View(ctx ViewContext) string
	// Title returns the view's title for the title bar.
	Title() string
	// HelpKeys returns the help text for the bottom bar.
	HelpKeys() string
}
