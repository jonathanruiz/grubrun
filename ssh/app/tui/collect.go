package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"grubrun-ssh/app"
)

// loadTimeout bounds the request that loads a run.
const loadTimeout = 15 * time.Second

// runLoadedMsg carries a freshly loaded run.
type runLoadedMsg struct{ run app.OrderRun }

// runLoadFailedMsg reports that loading a run failed.
type runLoadFailedMsg struct {
	runID string
	err   error
}

// collectPhase is where the collect screen is in its flow.
type collectPhase int

const (
	collectLoading collectPhase = iota
	collectFailed
	collectReady
)

// collectScreen shows one run: who is running it, from where, and the orders
// collected so far.
type collectScreen struct {
	sess  *session
	runID string
	phase collectPhase
	run   app.OrderRun
	err   error
}

func newCollectScreen(sess *session, runID string) collectScreen {
	return collectScreen{sess: sess, runID: runID}
}

func (c collectScreen) Init() tea.Cmd {
	return c.load()
}

// load returns a command that fetches the run from the server.
func (c collectScreen) load() tea.Cmd {
	ctx, api, runID := c.sess.ctx, c.sess.api, c.runID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, loadTimeout)
		defer cancel()
		run, err := api.GetOrderRun(ctx, runID)
		if err != nil {
			return runLoadFailedMsg{runID: runID, err: err}
		}
		return runLoadedMsg{run: run}
	}
}

func (c collectScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case runLoadedMsg:
		// Ignore results meant for a run this screen isn't showing.
		if msg.run.OrderId == c.runID {
			c.phase, c.run, c.err = collectReady, msg.run, nil
		}
	case runLoadFailedMsg:
		if msg.runID == c.runID {
			c.phase, c.err = collectFailed, msg.err
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "q":
			return c, navigate(screenMenu)
		case "r":
			if c.phase == collectFailed {
				c.phase, c.err = collectLoading, nil
				return c, c.load()
			}
		}
	}
	return c, nil
}

func (c collectScreen) View() string {
	st := c.sess.styles
	heading := st.Heading.Render("Run ") + st.Accent.Render(c.runID)

	switch c.phase {
	case collectLoading:
		return heading + "\n\n" + st.Muted.Render("Loading the run…")
	case collectFailed:
		return heading + "\n\n" +
			st.Error.Width(contentWidth(c.sess)).Render("Couldn't load the run. "+friendlyError(c.err)) + "\n\n" +
			st.Help.Render("r retry • esc back")
	}

	return heading + "\n\n" +
		c.details() + "\n\n" +
		c.ordersTable() + "\n\n" +
		st.Help.Render("esc back")
}

// details renders who is running the run, from where, and how full it is.
func (c collectScreen) details() string {
	st := c.sess.styles
	line := func(label, value string) string {
		return lipgloss.JoinHorizontal(lipgloss.Top, st.Label.Render(label), st.Text.Render(value))
	}
	return st.Box.Render(strings.Join([]string{
		line("Runner", c.run.Owner),
		line("From", c.run.Location),
		line("Contact", c.run.Email),
		line("Orders", fmt.Sprintf("%d of %d", len(c.run.Orders), c.run.MaxOrder)),
	}, "\n"))
}

// ordersTable renders the orders collected so far.
func (c collectScreen) ordersTable() string {
	st := c.sess.styles
	if len(c.run.Orders) == 0 {
		return st.Muted.Render("No orders yet.")
	}

	rows := make([][]string, len(c.run.Orders))
	for i, o := range c.run.Orders {
		rows[i] = []string{strconv.Itoa(i + 1), o.Owner, o.Order}
	}

	cell := lipgloss.NewStyle().Padding(0, 1)
	return table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(st.Border)).
		Headers("#", "Name", "Order").
		Rows(rows...).
		Width(contentWidth(c.sess)).
		Wrap(true).
		StyleFunc(func(row, col int) lipgloss.Style {
			switch {
			case row == table.HeaderRow:
				return cell.Inherit(st.Heading).Foreground(st.Primary)
			case col == 0:
				return cell.Inherit(st.Muted)
			default:
				return cell.Inherit(st.Text)
			}
		}).
		String()
}

// contentWidth is the width for wide content like tables: the terminal width
// minus the App padding, capped so lines stay readable.
func contentWidth(sess *session) int {
	const maxWidth = 80
	if sess.width <= 0 {
		return maxWidth
	}
	return max(30, min(maxWidth, sess.width-4))
}
