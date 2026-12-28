package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// menuItem is one choice on the main menu.
type menuItem struct {
	label string
	desc  string
	to    screenID
}

var menuItems = []menuItem{
	{label: "Start a run", desc: "Collect everyone's order for a food run", to: screenCreate},
	{label: "Join a run", desc: "Add your order to a run with its ID", to: screenJoin},
}

// menu is the first screen: choose to start or join a run.
type menu struct {
	sess   *session
	cursor int
}

func newMenu(sess *session) menu {
	return menu{sess: sess}
}

func (m menu) Init() tea.Cmd { return nil }

func (m menu) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "up", "k":
		m.cursor = (m.cursor - 1 + len(menuItems)) % len(menuItems)
	case "down", "j", "tab":
		m.cursor = (m.cursor + 1) % len(menuItems)
	case "1", "2":
		m.cursor = int(k.String()[0] - '1')
		return m, navigate(menuItems[m.cursor].to)
	case "enter", "space":
		return m, navigate(menuItems[m.cursor].to)
	case "q", "esc":
		return m, tea.Quit
	}
	return m, nil
}

func (m menu) View() string {
	st := m.sess.styles
	var b strings.Builder
	b.WriteString(st.Text.Render("Hi " + m.sess.user + ", what are we doing?"))
	b.WriteString("\n\n")
	for i, item := range menuItems {
		if i == m.cursor {
			b.WriteString(st.MenuSelected.Render("> " + item.label))
		} else {
			b.WriteString(st.MenuItem.Render(item.label))
		}
		b.WriteString("\n")
		b.WriteString(st.Muted.PaddingLeft(2).Render(item.desc))
		b.WriteString("\n\n")
	}
	b.WriteString(st.Help.Render("↑/↓ move • enter select • q quit"))
	return b.String()
}
