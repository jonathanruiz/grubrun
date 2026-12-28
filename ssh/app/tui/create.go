package tui

import (
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// maxOrdersLimit caps how many orders one run can collect.
const maxOrdersLimit = 99

// runForm holds what the user typed into the create form. Huh writes into
// these fields through pointers, so a runForm must not be copied while the
// form is live; createScreen keeps it behind a pointer.
type runForm struct {
	name     string
	email    string
	location string
	max      string
}

// createScreen collects the details for a new order run.
type createScreen struct {
	sess   *session
	values *runForm
	form   *huh.Form
}

func newCreateScreen(sess *session) createScreen {
	values := &runForm{name: sess.user}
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
	// Once the form is finished, esc returns to the menu.
	if c.form.State == huh.StateCompleted {
		if k, ok := msg.(tea.KeyPressMsg); ok && (k.String() == "esc" || k.String() == "q") {
			return c, navigate(screenMenu)
		}
		return c, nil
	}

	f, cmd := c.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		c.form = form
	}
	if c.form.State == huh.StateAborted {
		return c, navigate(screenMenu)
	}
	return c, cmd
}

func (c createScreen) View() string {
	st := c.sess.styles
	if c.form.State == huh.StateCompleted {
		return st.Heading.Render("Review your run") + "\n\n" +
			c.summary() + "\n\n" +
			st.Muted.Render("Submitting isn't wired up yet.") + "\n\n" +
			st.Help.Render("esc back")
	}
	return st.Heading.Render("Start a run") + "\n\n" +
		c.form.View() + "\n\n" +
		st.Help.Render("enter next • shift+tab back • esc cancel")
}

// summary renders the entered run details as label/value lines.
func (c createScreen) summary() string {
	st := c.sess.styles
	maxOrders, _ := strconv.Atoi(strings.TrimSpace(c.values.max))
	line := func(label, value string) string {
		return lipgloss.JoinHorizontal(lipgloss.Top, st.Label.Render(label), st.Text.Render(value))
	}
	return st.Box.Render(strings.Join([]string{
		line("Name", strings.TrimSpace(c.values.name)),
		line("Email", strings.TrimSpace(c.values.email)),
		line("From", strings.TrimSpace(c.values.location)),
		line("Max", strconv.Itoa(maxOrders)),
	}, "\n"))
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
