// Package tui contains the Bubble Tea models for the grubrun SSH client.
package tui

import (
	"context"
	"errors"
	"net"
	"strings"

	tea "charm.land/bubbletea/v2"

	"grubrun-ssh/app"
)

// screenID names a screen the root model can show.
type screenID int

const (
	screenMenu screenID = iota
	screenCreate
	screenJoin
	screenRun // one run's live view; needs a run ID
)

// screen is one page of the TUI. The root model owns the current screen and
// forwards messages to it.
type screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (screen, tea.Cmd)
	// View renders the screen body. The root model adds the title.
	View() string
}

// navigateMsg asks the root model to switch to another screen. runID is set
// for screenRun.
type navigateMsg struct {
	to    screenID
	runID string
}

// navigate returns a command that switches to the given screen.
func navigate(to screenID) tea.Cmd {
	return func() tea.Msg { return navigateMsg{to: to} }
}

// openRun returns a command that switches to the live view of a run.
func openRun(runID string) tea.Cmd {
	return func() tea.Msg { return navigateMsg{to: screenRun, runID: runID} }
}

// backend is the part of the grubrun API the TUI uses. *app.Client
// implements it; tests can substitute a fake.
type backend interface {
	CreateOrderRun(ctx context.Context, run app.OrderRun) (app.OrderRun, error)
}

// session is state shared by every screen in one SSH session. Screens hold a
// pointer to it; only the root model's Update changes it, and Bubble Tea runs
// Update and View on one goroutine, so no locking is needed.
type session struct {
	// ctx is cancelled when the SSH session ends, stopping any requests
	// still in flight.
	ctx    context.Context
	api    backend
	links  ShareLinks
	user   string
	styles Styles
	isDark bool
	width  int
	height int
}

// Model is the root Bubble Tea model served to each SSH session. It tracks
// the terminal, routes messages to the current screen, and switches screens.
type Model struct {
	sess    *session
	current screen
}

// New returns the root model for a session belonging to user. ctx should end
// with the SSH session; api is used for every backend call; links say where
// others can join a run.
func New(ctx context.Context, user string, api backend, links ShareLinks) Model {
	sess := &session{
		ctx:   ctx,
		api:   api,
		links: links,
		user:  user,
		// Assume a dark background until the terminal tells us otherwise.
		styles: NewStyles(true),
		isDark: true,
	}
	return Model{sess: sess, current: newMenu(sess)}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.current.Init())
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.sess.width, m.sess.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.sess.isDark = msg.IsDark()
		m.sess.styles = NewStyles(m.sess.isDark)
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case navigateMsg:
		m.current = m.screenFor(msg)
		return m, m.current.Init()
	}

	var cmd tea.Cmd
	m.current, cmd = m.current.Update(msg)
	return m, cmd
}

// screenFor builds a fresh screen for a navigation request.
func (m Model) screenFor(nav navigateMsg) screen {
	switch nav.to {
	case screenCreate:
		return newCreateScreen(m.sess)
	case screenJoin:
		return newJoinScreen(m.sess)
	case screenRun:
		return newPlaceholder(m.sess, "Run "+nav.runID)
	default:
		return newMenu(m.sess)
	}
}

// View implements tea.Model.
func (m Model) View() tea.View {
	st := m.sess.styles
	var b strings.Builder
	b.WriteString(st.Title.Render("Grub Run"))
	b.WriteString("\n\n")
	b.WriteString(m.current.View())

	v := tea.NewView(st.App.Render(b.String()))
	v.AltScreen = true
	return v
}

// placeholder stands in for a screen that isn't built yet.
type placeholder struct {
	sess  *session
	title string
}

func newPlaceholder(sess *session, title string) placeholder {
	return placeholder{sess: sess, title: title}
}

func (p placeholder) Init() tea.Cmd { return nil }

func (p placeholder) Update(msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && (k.String() == "esc" || k.String() == "q") {
		return p, navigate(screenMenu)
	}
	return p, nil
}

func (p placeholder) View() string {
	st := p.sess.styles
	return st.Heading.Render(p.title) + "\n\n" +
		st.Muted.Render("Coming soon.") + "\n\n" +
		st.Help.Render("esc back")
}

// friendlyError turns a backend error into a sentence for the user. The
// details of network failures mean nothing to someone on the other end of
// an SSH session.
func friendlyError(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return "The Grub Run server took too long to respond. Try again in a moment."
	case errors.As(err, &netErr):
		return "Can't reach the Grub Run server. Try again in a moment."
	case errors.Is(err, app.ErrRunNotFound):
		return "There's no run with that ID."
	default:
		return "Something went wrong: " + err.Error()
	}
}
