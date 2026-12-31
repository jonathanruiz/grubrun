package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"grubrun-ssh/app"
	"grubrun-ssh/app/tui"
)

// uiTimeout bounds how long a test waits for text to appear on screen.
const uiTimeout = 3 * time.Second

// startTUI runs the root model against api in a virtual 100x40 terminal.
func startTUI(t *testing.T, api *app.Client, links tui.ShareLinks) *teatest.TestModel {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	tm := teatest.NewTestModel(t, tui.New(ctx, "ada", api, links), teatest.WithInitialTermSize(100, 40))
	t.Cleanup(func() { tm.Quit() })
	return tm
}

// waitForText waits until every one of texts has appeared on screen since
// the last wait. Escape codes are stripped first, so only visible text counts.
func waitForText(t *testing.T, tm *teatest.TestModel, texts ...string) {
	t.Helper()
	waitForTextWithin(t, tm, uiTimeout, texts...)
}

// waitForTextWithin is waitForText with a custom timeout.
func waitForTextWithin(t *testing.T, tm *teatest.TestModel, timeout time.Duration, texts ...string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		plain := ansi.Strip(string(b))
		for _, s := range texts {
			if !strings.Contains(plain, s) {
				return false
			}
		}
		return true
	}, teatest.WithDuration(timeout), teatest.WithCheckInterval(10*time.Millisecond))
}

// press sends a single special key, like enter or esc.
func press(tm *teatest.TestModel, code rune) {
	tm.Send(tea.KeyPressMsg{Code: code})
}

// fieldSettle is how long to let Huh move focus after enter. Huh advances to
// the next field through an async command, so keys sent immediately after
// enter can still land in the previous field.
const fieldSettle = 150 * time.Millisecond

// fillCreateForm opens the create screen from the menu and enters values
// into the fields after Name, in order: email, location, max orders, open for
// (minutes). Name is prefilled with the SSH user and accepted as is. Open for
// is prefilled with 60; given only the first three values, that default is
// accepted, which submits the form. Pass fewer values to stop at a field,
// e.g. to check its validation error.
func fillCreateForm(t *testing.T, tm *teatest.TestModel, values ...string) {
	t.Helper()
	if len(values) == 3 {
		values = append(values, "")
	}
	waitForText(t, tm, "Start a run", "Join a run")
	tm.Type("1")
	waitForText(t, tm, "Your name")
	for i, value := range append([]string{"" /* keep "ada" */}, values...) {
		if i == 4 && value != "" {
			// Clear the prefilled 60 before typing a new length.
			press(tm, tea.KeyBackspace)
			press(tm, tea.KeyBackspace)
		}
		tm.Type(value)
		press(tm, tea.KeyEnter)
		time.Sleep(fieldSettle)
	}
}

func TestMenuShowsChoicesAndQuits(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	waitForText(t, tm, "Grub Run", "Hi ada", "Start a run", "Join a run")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(uiTimeout))
}

func TestMenuCtrlCQuits(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	waitForText(t, tm, "Start a run")
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(uiTimeout))
}

func TestMenuArrowKeysAndEnter(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	waitForText(t, tm, "> Start a run")
	press(tm, tea.KeyDown)
	waitForText(t, tm, "> Join a run")
	press(tm, tea.KeyUp)
	waitForText(t, tm, "> Start a run")
	press(tm, tea.KeyEnter)
	waitForText(t, tm, "Your name")
}

func TestCreateRunSuccess(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	// Surrounding spaces should be trimmed before sending.
	fillCreateForm(t, tm, "ada@example.com", "  Tacos on 5th  ", "5")

	waitForText(t, tm, "Run created", "RUN01", "Share the run ID with your group")

	run, err := fb.client().GetOrderRun(context.Background(), "RUN01")
	if err != nil {
		t.Fatalf("run was not created on the server: %v", err)
	}
	want := app.OrderRun{OrderId: "RUN01", Owner: "ada", Email: "ada@example.com", Location: "Tacos on 5th", MaxOrder: 5, Orders: []app.Order{}}
	if run.OrderId != want.OrderId || run.Owner != want.Owner || run.Email != want.Email ||
		run.Location != want.Location || run.MaxOrder != want.MaxOrder {
		t.Fatalf("server got %+v, want %+v", run, want)
	}

	// enter returns to the menu.
	press(tm, tea.KeyEnter)
	waitForText(t, tm, "Hi ada")
}

func TestCreateRunDefaultsToOneHour(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	fillCreateForm(t, tm, "ada@example.com", "Tacos", "5")
	waitForText(t, tm, "Run created", "Open for", "1 hour")

	run, err := fb.client().GetOrderRun(context.Background(), "RUN01")
	if err != nil {
		t.Fatalf("run was not created on the server: %v", err)
	}
	if run.TTLMinutes != 60 {
		t.Fatalf("server got ttlMinutes %d, want 60", run.TTLMinutes)
	}
}

func TestCreateRunChoosesHowLongItStaysOpen(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	fillCreateForm(t, tm, "ada@example.com", "Tacos", "5", "1440")

	waitForText(t, tm, "Run created", "24 hours")
	run, err := fb.client().GetOrderRun(context.Background(), "RUN01")
	if err != nil {
		t.Fatalf("run was not created on the server: %v", err)
	}
	if run.TTLMinutes != 1440 {
		t.Fatalf("server got ttlMinutes %d, want 1440", run.TTLMinutes)
	}
	if d := run.ExpiresAt.Sub(run.CreatedAt); d != 24*time.Hour {
		t.Fatalf("run closes %v after it was created, want 24h", d)
	}
}

func TestCreateRunShareHints(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{
		SSHAddr: "grubrun.example.com:23234",
		WebURL:  "https://grubrun.example.com/",
	})

	fillCreateForm(t, tm, "ada@example.com", "Tacos", "5")

	waitForText(t, tm,
		"Share it with your group",
		"https://grubrun.example.com/order/RUN01",
		"ssh -p 23234 grubrun.example.com",
	)
}

func TestCreateRunValidation(t *testing.T) {
	// Each case fills fields up to and including the invalid one.
	tests := []struct {
		name      string
		values    []string // email, location, max orders, open for
		wantError string
	}{
		{"bad email", []string{"not-an-email"}, "enter a valid email address"},
		{"email with display name", []string{"Ada <ada@example.com>"}, "enter a valid email address"},
		{"blank location", []string{"ada@example.com", "   "}, "location is required"},
		{"zero max", []string{"ada@example.com", "Tacos", "0"}, "enter a number from 1 to 99"},
		{"non-number max", []string{"ada@example.com", "Tacos", "ab"}, "enter a number from 1 to 99"},
		{"zero minutes", []string{"ada@example.com", "Tacos", "5", "0"}, "enter minutes from 1 to 1440"},
		{"over 24 hours", []string{"ada@example.com", "Tacos", "5", "1441"}, "enter minutes from 1 to 1440"},
		{"non-number minutes", []string{"ada@example.com", "Tacos", "5", "1h"}, "enter minutes from 1 to 1440"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fb := newFakeBackend(t)
			tm := startTUI(t, fb.client(), tui.ShareLinks{})

			fillCreateForm(t, tm, tt.values...)
			waitForText(t, tm, tt.wantError)

			// Nothing may reach the server while the form is invalid.
			time.Sleep(100 * time.Millisecond)
			if _, err := fb.client().GetOrderRun(context.Background(), "RUN01"); err == nil {
				t.Fatal("an invalid form must not create a run")
			}
		})
	}
}

func TestCreateRunServerErrorThenRetry(t *testing.T) {
	fb := newFakeBackend(t)
	fb.failHTTP(http.StatusInternalServerError, "database on fire")
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	fillCreateForm(t, tm, "ada@example.com", "Tacos", "5")
	// The message wraps to the form width, so match a piece that fits on
	// one line.
	waitForText(t, tm, "Couldn't create the run", "server returned 500", "enter retry")

	fb.failHTTP(0, "")
	press(tm, tea.KeyEnter)
	waitForText(t, tm, "Run created", "RUN01")
}

func TestCreateRunServerDown(t *testing.T) {
	fb := newFakeBackend(t)
	api := fb.client()
	fb.srv.Close()
	tm := startTUI(t, api, tui.ShareLinks{})

	fillCreateForm(t, tm, "ada@example.com", "Tacos", "5")
	waitForText(t, tm, "Can't reach the Grub Run server")

	press(tm, tea.KeyEscape)
	waitForText(t, tm, "Hi ada")
}

func TestCreateFormEscCancels(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	waitForText(t, tm, "Start a run")
	tm.Type("1")
	waitForText(t, tm, "Your name")
	press(tm, tea.KeyEscape)
	waitForText(t, tm, "Hi ada", "Join a run")
}
