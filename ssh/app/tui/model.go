// Package tui contains the Bubble Tea models for the grubrun SSH client.
package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// Model is the root Bubble Tea model served to each SSH session.
type Model struct {
	user   string
	width  int
	height int
}

// New returns the root model for a session belonging to user.
func New(user string) Model {
	return Model{user: user}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		}
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() tea.View {
	s := fmt.Sprintf(
		"Welcome to Grub Run, %s!\n\nYour terminal is %dx%d.\n\nPress q to quit.\n",
		m.user, m.width, m.height,
	)
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}
