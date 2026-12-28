package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// runIDLength is the length of a run ID; see GenerateRandomString in
// server/app/ids.go.
const runIDLength = 5

// joinScreen asks for the ID of a run to join.
type joinScreen struct {
	sess  *session
	runID *string // Huh writes the input here; kept behind a pointer
	form  *huh.Form
}

func newJoinScreen(sess *session) joinScreen {
	runID := new(string)
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Run ID").
				Description("The 5-character code from whoever started the run.").
				Placeholder("AB12C").
				Value(runID).
				CharLimit(runIDLength + 2). // room for stray spaces
				Validate(validateRunID),
		),
	).
		WithTheme(formTheme(sess)).
		WithKeyMap(formKeyMap()).
		WithWidth(formWidth(sess))

	return joinScreen{sess: sess, runID: runID, form: form}
}

func (j joinScreen) Init() tea.Cmd {
	return j.form.Init()
}

func (j joinScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	f, cmd := j.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		j.form = form
	}
	switch j.form.State {
	case huh.StateAborted:
		return j, navigate(screenMenu)
	case huh.StateCompleted:
		return j, tea.Batch(cmd, openRun(normalizeRunID(*j.runID)))
	}
	return j, cmd
}

func (j joinScreen) View() string {
	st := j.sess.styles
	return st.Heading.Render("Join a run") + "\n\n" +
		j.form.View() + "\n\n" +
		st.Help.Render("enter join • esc cancel")
}

// normalizeRunID trims and uppercases a typed run ID, so "ab12c " works.
func normalizeRunID(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// validateRunID accepts runIDLength letters and digits, in any case.
func validateRunID(s string) error {
	id := normalizeRunID(s)
	if id == "" {
		return errors.New("enter the run ID")
	}
	if len(id) != runIDLength || strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) >= 0 {
		return errors.New("a run ID is 5 letters and numbers, like AB12C")
	}
	return nil
}
