package tui

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"grubrun-ssh/app"
)

// maxOrdersLimit caps how many orders one run can collect.
const maxOrdersLimit = 99

// How long, in minutes, a run can stay open. They match the server's limits
// (server/app/validate.go); the form starts at the server's default.
const (
	minTTL     = 1
	maxTTL     = 24 * 60
	defaultTTL = 60
)

// createTimeout bounds the create request, on top of the session's context.
const createTimeout = 15 * time.Second

// runForm holds what the user typed into the create form. Huh writes into
// these fields through pointers, so a runForm must not be copied while the
// form is live; createScreen keeps it behind a pointer.
type runForm struct {
	name     string
	email    string
	location string
	max      string
	ttl      string // minutes
}

// orderRun converts the form values into the run to send to the server.
// Validation has already passed, so max and ttl parse.
func (v *runForm) orderRun() app.OrderRun {
	maxOrders, _ := strconv.Atoi(strings.TrimSpace(v.max))
	ttl, _ := strconv.Atoi(strings.TrimSpace(v.ttl))
	return app.OrderRun{
		Owner:      strings.TrimSpace(v.name),
		Email:      strings.TrimSpace(v.email),
		Location:   strings.TrimSpace(v.location),
		MaxOrder:   maxOrders,
		TTLMinutes: ttl,
	}
}

// createPhase is where the create screen is in its flow.
type createPhase int

const (
	phaseForm       createPhase = iota // filling in the form
	phaseSubmitting                    // waiting for the server
	phaseFailed                        // the server call failed
	phaseCreated                       // the run exists
)

// runCreatedMsg reports a successful create.
type runCreatedMsg struct{ run app.OrderRun }

// runCreateFailedMsg reports a failed create.
type runCreateFailedMsg struct{ err error }

// createScreen collects the details for a new order run and creates it.
type createScreen struct {
	sess    *session
	values  *runForm
	form    *huh.Form
	phase   createPhase
	created app.OrderRun
	err     error
}

func newCreateScreen(sess *session) createScreen {
	values := &runForm{name: sess.user, ttl: strconv.Itoa(defaultTTL)}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Your name").
				Value(&values.name).
				CharLimit(50).
				Validate(validateRequired("name")),
			huh.NewInput().
				Title("Email").
				Description("So people can reach you about the run.").
				Placeholder("you@example.com").
				Value(&values.email).
				CharLimit(100).
				Validate(validateEmail),
			huh.NewInput().
				Title("Where from?").
				Placeholder("Taqueria on 5th").
				Value(&values.location).
				CharLimit(80).
				Validate(validateRequired("location")),
			huh.NewInput().
				Title("Max orders").
				Description(fmt.Sprintf("How many orders you can carry (1-%d).", maxOrdersLimit)).
				Placeholder("10").
				Value(&values.max).
				CharLimit(2).
				Validate(validateMaxOrders),
			huh.NewInput().
				Title("Open for (minutes)").
				Description(fmt.Sprintf("How long people have to add their orders (%d-%d, up to 24 hours).", minTTL, maxTTL)).
				Value(&values.ttl).
				CharLimit(4).
				Validate(validateTTL),
		),
	).
		WithTheme(formTheme(sess)).
		WithKeyMap(formKeyMap()).
		WithWidth(formWidth(sess))

	return createScreen{sess: sess, values: values, form: form}
}

func (c createScreen) Init() tea.Cmd {
	return c.form.Init()
}

func (c createScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case runCreatedMsg:
		c.phase, c.created, c.err = phaseCreated, msg.run, nil
		return c, nil
	case runCreateFailedMsg:
		c.phase, c.err = phaseFailed, msg.err
		return c, nil
	}

	switch c.phase {
	case phaseForm:
		f, cmd := c.form.Update(msg)
		if form, ok := f.(*huh.Form); ok {
			c.form = form
		}
		switch c.form.State {
		case huh.StateAborted:
			return c, navigate(screenMenu)
		case huh.StateCompleted:
			c.phase = phaseSubmitting
			return c, tea.Batch(cmd, c.submit())
		}
		return c, cmd

	case phaseFailed:
		if k, ok := msg.(tea.KeyPressMsg); ok {
			switch k.String() {
			case "enter", "r":
				c.phase, c.err = phaseSubmitting, nil
				return c, c.submit()
			case "esc", "q":
				return c, navigate(screenMenu)
			}
		}

	case phaseCreated:
		if k, ok := msg.(tea.KeyPressMsg); ok && (k.String() == "esc" || k.String() == "q" || k.String() == "enter") {
			return c, navigate(screenMenu)
		}
	}
	return c, nil
}

// submit returns a command that creates the run on the server.
func (c createScreen) submit() tea.Cmd {
	run := c.values.orderRun()
	ctx, api := c.sess.ctx, c.sess.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, createTimeout)
		defer cancel()
		created, err := api.CreateOrderRun(ctx, run)
		if err != nil {
			return runCreateFailedMsg{err: err}
		}
		return runCreatedMsg{run: created}
	}
}

func (c createScreen) View() string {
	st := c.sess.styles
	switch c.phase {
	case phaseSubmitting:
		return st.Heading.Render("Start a run") + "\n\n" +
			c.summary() + "\n\n" +
			st.Muted.Render("Creating your run…")
	case phaseFailed:
		return st.Heading.Render("Start a run") + "\n\n" +
			c.summary() + "\n\n" +
			st.Error.Width(formWidth(c.sess)).Render("Couldn't create the run. "+friendlyError(c.err)) + "\n\n" +
			st.Help.Render("enter retry • esc back")
	case phaseCreated:
		return c.createdView()
	}
	return st.Heading.Render("Start a run") + "\n\n" +
		c.form.View() + "\n\n" +
		st.Help.Render("enter next • shift+tab back • esc cancel")
}

// createdView shows the new run's ID and how others can join it.
func (c createScreen) createdView() string {
	st := c.sess.styles
	id := c.created.OrderId
	var b strings.Builder

	b.WriteString(st.Success.Bold(true).Render("✓ Run created"))
	b.WriteString("\n\n")
	b.WriteString(c.summary())
	b.WriteString("\n\n")
	b.WriteString(st.Text.Render("Run ID  "))
	b.WriteString(st.Accent.Render(id))
	b.WriteString("\n\n")

	links := c.sess.links
	web, ssh := links.webRunURL(id), links.sshCommand()
	if web == "" && ssh == "" {
		b.WriteString(st.Text.Render("Share the run ID with your group so they can join."))
	} else {
		b.WriteString(st.Text.Render("Share it with your group:"))
		b.WriteString("\n")
		hint := func(label, value, note string) {
			b.WriteString("\n")
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
				st.Label.Render(label), st.Accent.UnsetBold().Render(value)))
			if note != "" {
				b.WriteString("\n")
				b.WriteString(st.Label.Render("") + st.Muted.Render(note))
			}
		}
		if web != "" {
			hint("Web", web, "")
		}
		if ssh != "" {
			hint("SSH", ssh, "then choose “Join a run” and enter "+id)
		}
	}

	b.WriteString("\n\n")
	b.WriteString(st.Help.Render("enter done"))
	return b.String()
}

// summary renders the run details as label/value lines.
func (c createScreen) summary() string {
	st := c.sess.styles
	run := c.values.orderRun()
	line := func(label, value string) string {
		return lipgloss.JoinHorizontal(lipgloss.Top, st.Label.Render(label), st.Text.Render(value))
	}
	return st.Box.Render(strings.Join([]string{
		line("Name", run.Owner),
		line("Email", run.Email),
		line("From", run.Location),
		line("Max", strconv.Itoa(run.MaxOrder)),
		line("Open for", formatTTL(run.TTLMinutes)),
	}, "\n"))
}

// formatTTL describes a run length in minutes, e.g. "45 minutes", "1 hour"
// or "1 hour 30 minutes".
func formatTTL(minutes int) string {
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return plural(m, "minute")
	case m == 0:
		return plural(h, "hour")
	}
	return plural(h, "hour") + " " + plural(m, "minute")
}

// validateTTL accepts a whole number of minutes from minTTL to maxTTL.
func validateTTL(s string) error {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < minTTL || n > maxTTL {
		return fmt.Errorf("enter minutes from %d to %d", minTTL, maxTTL)
	}
	return nil
}

// validateRequired rejects blank input for the named field.
func validateRequired(field string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
}

// validateEmail accepts a bare address like ada@example.com.
func validateEmail(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return errors.New("email is required")
	}
	addr, err := mail.ParseAddress(s)
	// ParseAddress also accepts "Ada <ada@example.com>"; only take bare
	// addresses, and require a dot in the domain like the web form does.
	if err != nil || addr.Address != s || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return errors.New("enter a valid email address")
	}
	return nil
}

// validateMaxOrders accepts a whole number from 1 to maxOrdersLimit.
func validateMaxOrders(s string) error {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > maxOrdersLimit {
		return fmt.Errorf("enter a number from 1 to %d", maxOrdersLimit)
	}
	return nil
}

// formTheme builds a Huh theme from the session's palette.
func formTheme(sess *session) huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles {
		// Use the session's own light/dark answer so the form always
		// matches the rest of the screen.
		st := sess.styles
		t := huh.ThemeCharm(sess.isDark)

		t.Focused.Base = t.Focused.Base.BorderForeground(st.Primary)
		t.Focused.Card = t.Focused.Base
		t.Focused.Title = st.Heading
		t.Focused.Description = st.Muted
		t.Focused.ErrorIndicator = st.Error.SetString(" *")
		t.Focused.ErrorMessage = st.Error
		t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(st.Primary)
		t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(st.Primary)
		t.Focused.TextInput.Placeholder = st.Muted.Faint(true)
		t.Focused.TextInput.Text = st.Text

		t.Blurred = t.Focused
		t.Blurred.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
		t.Blurred.Card = t.Blurred.Base
		t.Blurred.Title = st.Muted
		t.Blurred.TextInput.Prompt = st.Muted
		return t
	})
}

// formKeyMap is Huh's default keymap with esc as the way out. ctrl+c never
// reaches the form: the root model quits on it first.
func formKeyMap() *huh.KeyMap {
	km := huh.NewDefaultKeyMap()
	km.Quit.SetKeys("esc")
	return km
}

// formWidth fits forms to the terminal, capped so lines stay readable.
func formWidth(sess *session) int {
	const maxWidth = 60
	if sess.width <= 0 {
		return maxWidth
	}
	// Leave room for the App padding.
	return max(20, min(maxWidth, sess.width-4))
}
