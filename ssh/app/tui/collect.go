package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"grubrun-ssh/app"
)

// loadTimeout bounds the request that loads a run.
const loadTimeout = 15 * time.Second

// Reconnect delays after the live connection drops: they double from
// reconnectMinDelay up to reconnectMaxDelay.
const (
	reconnectMinDelay = time.Second
	reconnectMaxDelay = 10 * time.Second
)

// errRunGone means a run that was open no longer exists. The server deletes
// runs an hour after they close, and forgets every run when it restarts.
var errRunGone = errors.New("run has closed or no longer exists")

// clockTick is how often the collect screen updates its countdown.
const clockTick = time.Second

// collectToken identifies one collect screen, so delayed messages like a
// reconnect timer can't act on a later screen for the same run. It has a
// field because pointers to zero-size values may compare equal.
type collectToken struct{ _ byte }

// subscribeFailedMsg reports that opening the live connection failed.
type subscribeFailedMsg struct {
	token *collectToken
	err   error
}

// clockTickMsg moves the collect screen's clock forward, to count down to
// the run closing.
type clockTickMsg struct {
	token *collectToken
	now   time.Time
}

// reconnectMsg says it's time to try the live connection again.
type reconnectMsg struct{ token *collectToken }

// runLoadedMsg carries a freshly loaded run.
type runLoadedMsg struct{ run app.OrderRun }

// subscribedMsg reports that the live connection for a run is open.
type subscribedMsg struct {
	token *collectToken
	sub   *app.Subscription
}

// runUpdatedMsg carries a live update from sub.
type runUpdatedMsg struct {
	sub *app.Subscription
	run app.OrderRun
}

// subscriptionEndedMsg reports that sub stopped delivering updates.
type subscriptionEndedMsg struct {
	sub *app.Subscription
	err error
}

// orderSentMsg reports that an order went out on sub. The run itself comes
// back as a runUpdatedMsg once the server broadcasts it.
type orderSentMsg struct{ sub *app.Subscription }

// orderSendFailedMsg reports that sending an order on sub failed.
type orderSendFailedMsg struct {
	sub *app.Subscription
	err error
}

// orderEntry holds what the user typed into the add-order form. Huh writes
// into it through pointers, so it lives behind a pointer.
type orderEntry struct {
	name  string
	order string
}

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
// collected so far, kept up to date over a WebSocket.
type collectScreen struct {
	sess  *session
	runID string
	phase collectPhase
	run   app.OrderRun
	err   error
	// now is the screen's clock, moved on by clockTickMsg. Keeping it in
	// the model means View and Update agree on whether the run is closed.
	now time.Time

	// ctx lives as long as the screen; cancel ends the subscription.
	ctx          context.Context
	cancel       context.CancelFunc
	token        *collectToken
	sub          *app.Subscription // nil until connected
	live         bool              // sub is delivering updates
	reconnecting bool              // a reconnect is scheduled or underway
	retries      int               // reconnect attempts since last connected

	// The add-order form, shown under the orders.
	entry   *orderEntry
	form    *huh.Form
	sending bool
	sent    bool  // the last order went out; cleared on the next edit
	sendErr error // why the last order didn't go out
}

func newCollectScreen(sess *session, runID string) collectScreen {
	ctx, cancel := context.WithCancel(sess.ctx)
	entry := &orderEntry{name: sess.user}
	return collectScreen{
		sess: sess, runID: runID, ctx: ctx, cancel: cancel, token: &collectToken{},
		entry: entry, form: newOrderForm(sess, entry), now: time.Now(),
	}
}

// newOrderForm builds the add-order form, writing into entry.
func newOrderForm(sess *session, entry *orderEntry) *huh.Form {
	return huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Your name").
				Value(&entry.name).
				CharLimit(50).
				Validate(validateRequired("name")),
			huh.NewInput().
				Title("Your order").
				Placeholder("2 al pastor, no onions").
				Value(&entry.order).
				CharLimit(200).
				Validate(validateRequired("order")),
		),
	).
		WithTheme(formTheme(sess)).
		WithKeyMap(formKeyMap()).
		WithWidth(formWidth(sess)).
		WithShowHelp(false)
}

// sendOrder returns a command that sends the entered order on sub.
func (c collectScreen) sendOrder() tea.Cmd {
	sub := c.sub
	order := app.Order{
		Owner: strings.TrimSpace(c.entry.name),
		Order: strings.TrimSpace(c.entry.order),
	}
	return func() tea.Msg {
		if err := sub.Send(order); err != nil {
			return orderSendFailedMsg{sub: sub, err: err}
		}
		return orderSentMsg{sub: sub}
	}
}

// Close ends the live connection. The root model calls it when the user
// leaves the screen.
func (c collectScreen) Close() {
	c.cancel()
}

func (c collectScreen) Init() tea.Cmd {
	return tea.Batch(c.connect(), c.form.Init(), c.tick())
}

// tick returns a command that moves the screen's clock on after clockTick.
func (c collectScreen) tick() tea.Cmd {
	token := c.token
	return tea.Tick(clockTick, func(now time.Time) tea.Msg { return clockTickMsg{token: token, now: now} })
}

// takingOrders reports whether the run is shown and still accepts orders:
// it isn't full, and it hasn't closed.
func (c collectScreen) takingOrders() bool {
	return c.phase == collectReady && !c.run.IsFull() && !c.run.IsClosed(c.now)
}

// connect returns a command that opens the live connection. The run is
// loaded once it is open, so no update can slip in between the two.
func (c collectScreen) connect() tea.Cmd {
	ctx, api, runID, token := c.ctx, c.sess.api, c.runID, c.token
	return func() tea.Msg {
		sub, err := api.Subscribe(ctx, runID)
		if err != nil {
			return subscribeFailedMsg{token: token, err: err}
		}
		return subscribedMsg{token: token, sub: sub}
	}
}

// scheduleReconnect marks the connection as down and returns a command that
// tries again after a delay that grows with each failed attempt.
func (c collectScreen) scheduleReconnect() (collectScreen, tea.Cmd) {
	c.sub, c.live, c.reconnecting = nil, false, true
	if c.ctx.Err() != nil {
		return c, nil // the screen is closed; stay down
	}
	delay := reconnectMaxDelay
	if c.retries < 4 { // 1s, 2s, 4s, 8s, then the cap
		delay = min(reconnectMinDelay<<c.retries, reconnectMaxDelay)
	}
	c.retries++
	token := c.token
	return c, tea.Tick(delay, func(time.Time) tea.Msg { return reconnectMsg{token: token} })
}

// waitForUpdate returns a command that delivers sub's next update, or
// reports that it ended.
func waitForUpdate(sub *app.Subscription) tea.Cmd {
	return func() tea.Msg {
		run, ok := <-sub.Updates()
		if !ok {
			return subscriptionEndedMsg{sub: sub, err: sub.Err()}
		}
		return runUpdatedMsg{sub: sub, run: run}
	}
}

// load returns a command that fetches the run from the server.
func (c collectScreen) load() tea.Cmd {
	ctx, api, runID := c.ctx, c.sess.api, c.runID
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
	case subscribedMsg:
		if msg.token != c.token {
			msg.sub.Close() // a connection for a screen that's gone
			return c, nil
		}
		c.sub, c.live, c.reconnecting, c.retries = msg.sub, true, false, 0
		// Load (again, after a reconnect) to catch up on anything missed
		// while the connection was down.
		return c, tea.Batch(c.load(), waitForUpdate(c.sub))

	case subscribeFailedMsg:
		if msg.token != c.token {
			return c, nil
		}
		if c.phase == collectReady {
			// Keep showing the run and keep trying.
			return c.scheduleReconnect()
		}
		c.phase, c.err = collectFailed, msg.err

	case clockTickMsg:
		if msg.token != c.token || c.ctx.Err() != nil {
			return c, nil // a screen that's gone stops ticking
		}
		c.now = msg.now
		return c, c.tick()

	case reconnectMsg:
		if msg.token != c.token || c.ctx.Err() != nil {
			return c, nil
		}
		return c, c.connect()

	case runUpdatedMsg:
		if msg.sub != c.sub {
			return c, nil
		}
		c.phase, c.run, c.err = collectReady, msg.run, nil
		return c, waitForUpdate(c.sub)

	case subscriptionEndedMsg:
		if msg.sub == c.sub {
			// The connection dropped without us leaving the screen.
			return c.scheduleReconnect()
		}

	case runLoadedMsg:
		// Ignore results meant for a run this screen isn't showing, and a
		// load that a live update has already overtaken: orders are only
		// ever appended, so the run with more orders is the newer one.
		if msg.run.OrderId == c.runID &&
			(c.phase != collectReady || len(msg.run.Orders) >= len(c.run.Orders)) {
			c.phase, c.run, c.err = collectReady, msg.run, nil
		}
	case runLoadFailedMsg:
		if msg.runID != c.runID {
			return c, nil
		}
		switch {
		case c.phase != collectReady:
			c.phase, c.err = collectFailed, msg.err
		case errors.Is(msg.err, app.ErrRunNotFound):
			// The run was there and now isn't: the server restarted.
			c.phase, c.err = collectFailed, errRunGone
		}
		// Any other failure while the run is shown is a reload after a
		// reconnect; live updates will bring the run up to date.
	case orderSentMsg:
		if msg.sub == c.sub {
			// Keep the name for the next order; clear the order itself.
			c.sending, c.sent, c.sendErr = false, true, nil
			c.entry.order = ""
			c.form = newOrderForm(c.sess, c.entry)
			return c, c.form.Init()
		}

	case orderSendFailedMsg:
		if msg.sub == c.sub {
			// Keep what was typed so enter sends it again.
			c.sending, c.sendErr = false, msg.err
			c.form = newOrderForm(c.sess, c.entry)
			return c, c.form.Init()
		}

	case tea.KeyPressMsg:
		if c.takingOrders() {
			// Every key goes to the form, so q can be typed into an order.
			if !c.sending {
				c.sent = false
			}
			return c.updateForm(msg)
		}
		switch msg.String() {
		case "esc", "q":
			return c, navigate(screenMenu)
		case "r":
			if c.phase == collectFailed {
				if c.sub != nil {
					c.sub.Close() // reconnect from scratch
				}
				c.phase, c.err, c.sub, c.live = collectLoading, nil, nil, false
				c.reconnecting, c.retries = false, 0
				return c, c.connect()
			}
		}
		return c, nil
	}

	// Anything else (cursor blinks, window size) may be for the form.
	return c.updateForm(msg)
}

// updateForm passes msg to the add-order form and acts on the result.
func (c collectScreen) updateForm(msg tea.Msg) (screen, tea.Cmd) {
	if c.sending {
		return c, nil
	}
	f, cmd := c.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		c.form = form
	}
	switch c.form.State {
	case huh.StateAborted:
		return c, navigate(screenMenu)
	case huh.StateCompleted:
		// The run may have filled up or closed while this order was being
		// typed. The server would drop the order, so don't send it.
		if !c.takingOrders() {
			return c, nil
		}
		if !c.live {
			c.sendErr = errNotLive
			c.form = newOrderForm(c.sess, c.entry)
			return c, c.form.Init()
		}
		c.sending, c.sendErr = true, nil
		return c, tea.Batch(cmd, c.sendOrder())
	}
	return c, cmd
}

// errNotLive is shown when an order can't be sent because the live
// connection is down.
var errNotLive = errors.New("not connected to the run")

func (c collectScreen) View() string {
	st := c.sess.styles
	heading := st.Heading.Render("Run ") + st.Accent.Render(c.runID)
	if c.phase == collectReady {
		switch {
		case c.live:
			heading += "  " + st.Success.Render("● live")
		case c.reconnecting:
			heading += "  " + st.Muted.Render("○ reconnecting…")
		default:
			heading += "  " + st.Muted.Render("○ not live")
		}
	}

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
		c.addOrderView()
}

// addOrderView is the section under the orders: the add-order form, or a
// note that the run is full or closed.
func (c collectScreen) addOrderView() string {
	st := c.sess.styles
	if !c.takingOrders() {
		// Same wording as the web client's OrderCollect page.
		note := st.Accent.Render("This run is closed.")
		if c.run.IsFull() {
			note = st.Accent.Render("Maximum number of orders reached for this run.")
		}
		if c.sent {
			note = st.Success.Render("✓ Order sent") + "\n" + note
		}
		return note + "\n\n" + st.Help.Render("esc leave run")
	}
	return st.Heading.Render("Add your order") + "\n\n" +
		c.form.View() + "\n" +
		c.formStatus() + "\n\n" +
		st.Help.Render("enter next/send • shift+tab back • esc leave run")
}

// formStatus is the line under the add-order form.
func (c collectScreen) formStatus() string {
	st := c.sess.styles
	switch {
	case c.sending:
		return st.Muted.Render("Sending…")
	case c.sendErr != nil:
		return st.Error.Width(formWidth(c.sess)).Render("Couldn't send your order: " + sendErrorText(c.sendErr) + " Press enter to try again.")
	case c.sent:
		return st.Success.Render("✓ Order sent")
	}
	return ""
}

// sendErrorText explains a failed send.
func sendErrorText(err error) string {
	if errors.Is(err, errNotLive) {
		return "the live connection to the run is down."
	}
	return friendlyError(err)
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
		line("Closes", c.closesIn()),
	}, "\n"))
}

// closesIn says how long the run has left, e.g. "in 1h 05m" or "in 42s". It
// is relative because an SSH session doesn't tell the server the user's
// timezone, so a clock time could be in the wrong zone.
func (c collectScreen) closesIn() string {
	left := c.run.ExpiresAt.Sub(c.now)
	if left <= 0 {
		return "closed"
	}
	return "in " + formatRemaining(left)
}

// formatRemaining renders d, rounded down to the second, as "1h 05m",
// "12m 04s" or "42s".
func formatRemaining(d time.Duration) string {
	d = d.Truncate(time.Second)
	h, m, sec := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm %02ds", m, sec)
	}
	return fmt.Sprintf("%ds", sec)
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
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(st.Border)).
		Headers("#", "Name", "Order").
		Rows(rows...).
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
		})

	// Fit the table to its content, and only cap it, wrapping long orders,
	// when that is wider than the screen. Setting a width on a narrow table
	// would stretch its columns evenly to fill it.
	if lipgloss.Width(t.String()) > contentWidth(c.sess) {
		t.Width(contentWidth(c.sess))
	}
	return t.String()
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
