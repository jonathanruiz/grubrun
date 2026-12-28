package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"grubrun-ssh/app"
)

// runIDLength is the length of a run ID; see GenerateRandomString in
// server/app/ids.go.
const runIDLength = 5

// runFoundMsg reports that the run being joined exists.
type runFoundMsg struct{ runID string }

// runLookupFailedMsg reports that looking up the run being joined failed.
type runLookupFailedMsg struct {
	runID string
	err   error
}

// joinPhase is where the join screen is in its flow.
type joinPhase int

const (
	joinForm     joinPhase = iota // typing the ID
	joinChecking                  // asking the server whether it exists
	joinFailed                    // couldn't ask the server
)

// joinScreen asks for the ID of a run to join and checks it exists before
// opening it.
type joinScreen struct {
	sess     *session
	runID    *string // Huh writes the input here; kept behind a pointer
	form     *huh.Form
	phase    joinPhase
	checking string // the normalized ID being looked up
	err      error  // why the last lookup failed
}

func newJoinScreen(sess *session) joinScreen {
	runID := new(string)
	return joinScreen{sess: sess, runID: runID, form: newJoinForm(sess, runID)}
}

// newJoinForm builds the run ID form, writing into runID.
func newJoinForm(sess *session, runID *string) *huh.Form {
	return huh.NewForm(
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
}

func (j joinScreen) Init() tea.Cmd {
	return j.form.Init()
}

// lookup returns a command that checks the run exists.
func (j joinScreen) lookup() tea.Cmd {
	ctx, api, runID := j.sess.ctx, j.sess.api, j.checking
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, loadTimeout)
		defer cancel()
		if _, err := api.GetOrderRun(ctx, runID); err != nil {
			return runLookupFailedMsg{runID: runID, err: err}
		}
		return runFoundMsg{runID: runID}
	}
}

func (j joinScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case runFoundMsg:
		if j.phase == joinChecking && msg.runID == j.checking {
			return j, openRun(msg.runID)
		}
		return j, nil

	case runLookupFailedMsg:
		if j.phase != joinChecking || msg.runID != j.checking {
			return j, nil
		}
		j.err = msg.err
		if errors.Is(msg.err, app.ErrRunNotFound) {
			// Back to the form, keeping what was typed, to fix the ID.
			j.phase = joinForm
			j.form = newJoinForm(j.sess, j.runID)
			return j, j.form.Init()
		}
		j.phase = joinFailed
		return j, nil
	}

	switch j.phase {
	case joinChecking:
		if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
			return j, navigate(screenMenu)
		}
		return j, nil

	case joinFailed:
		if k, ok := msg.(tea.KeyPressMsg); ok {
			switch k.String() {
			case "enter", "r":
				j.phase, j.err = joinChecking, nil
				return j, j.lookup()
			case "esc", "q":
				return j, navigate(screenMenu)
			}
		}
		return j, nil
	}

	if _, ok := msg.(tea.KeyPressMsg); ok {
		j.err = nil // editing clears the last error
	}
	f, cmd := j.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		j.form = form
	}
	switch j.form.State {
	case huh.StateAborted:
		return j, navigate(screenMenu)
	case huh.StateCompleted:
		j.phase, j.checking = joinChecking, normalizeRunID(*j.runID)
		return j, tea.Batch(cmd, j.lookup())
	}
	return j, cmd
}

func (j joinScreen) View() string {
	st := j.sess.styles
	heading := st.Heading.Render("Join a run") + "\n\n"
	switch j.phase {
	case joinChecking:
		return heading + st.Muted.Render("Looking up run ") + st.Accent.Render(j.checking) + st.Muted.Render("…") +
			"\n\n" + st.Help.Render("esc cancel")
	case joinFailed:
		return heading +
			st.Error.Width(formWidth(j.sess)).Render("Couldn't look up run "+j.checking+". "+friendlyError(j.err)) +
			"\n\n" + st.Help.Render("enter retry • esc back")
	}
	view := heading + j.form.View()
	if j.err != nil {
		view += "\n" + st.Error.Render(friendlyError(j.err))
	}
	return view + "\n\n" + st.Help.Render("enter join • esc cancel")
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
