package tests

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"grubrun-ssh/app"
	"grubrun-ssh/app/tui"
)

// reconnectWait covers the collect view's first reconnect delay (1s).
const reconnectWait = 1500 * time.Millisecond

// joinRun opens "Join a run" from the menu and submits id.
func joinRun(t *testing.T, tm *teatest.TestModel, id string) {
	t.Helper()
	waitForText(t, tm, "Join a run")
	tm.Type("2")
	waitForText(t, tm, "Run ID")
	tm.Type(id)
	press(tm, tea.KeyEnter)
}

// addOrder fills in the add-order form under a run: the name is prefilled
// with the SSH user and kept, then order is typed and sent.
func addOrder(tm *teatest.TestModel, order string) {
	press(tm, tea.KeyEnter) // keep "ada"
	time.Sleep(fieldSettle)
	tm.Type(order)
	press(tm, tea.KeyEnter)
	time.Sleep(fieldSettle)
}

// startJoined starts the TUI and joins run, waiting until it is live. The
// wait consumes the first full frame, so tests that check the run's details
// should join with joinRun and check everything in one wait instead.
func startJoined(t *testing.T, fb *fakeBackend, run app.OrderRun) *teatest.TestModel {
	t.Helper()
	tm := startTUI(t, fb.client(), tui.ShareLinks{})
	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "Run "+run.OrderId, "● live")
	fb.waitForConns(t, 1)
	return tm
}

func TestJoinUnknownRunThenFix(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, "ZZZZZ")
	waitForText(t, tm, "There's no run with that ID")

	// The typed ID is kept; replace it with the real one.
	for range 5 {
		press(tm, tea.KeyBackspace)
	}
	tm.Type(run.OrderId)
	press(tm, tea.KeyEnter)
	waitForText(t, tm, "Run "+run.OrderId, "● live")
}

func TestJoinLowercaseID(t *testing.T) {
	fb := newFakeBackend(t)
	fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, " run01")
	waitForText(t, tm, "Run RUN01", "● live")
}

func TestJoinInvalidID(t *testing.T) {
	fb := newFakeBackend(t)
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, "ab-1c")
	waitForText(t, tm, "a run ID is 5 letters and numbers")
}

func TestJoinServerDownThenRetry(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	fb.failHTTP(500, "boom")
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "Couldn't look up run", "enter retry")

	fb.failHTTP(0, "")
	press(tm, tea.KeyEnter)
	waitForText(t, tm, "Run "+run.OrderId, "● live")
}

func TestCollectShowsRun(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{
		Owner: "Cy", Email: "cy@example.com", Location: "Tacos on 5th", MaxOrder: 3,
		Orders: []app.Order{{Owner: "Di", Order: "Carnitas"}},
	})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	// Check the first full frame in one wait: later frames only redraw
	// what changed.
	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "● live", "Cy", "Tacos on 5th", "cy@example.com", "1 of 3", "Di", "Carnitas", "Add your order")
}

func TestCollectEmptyRun(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "No orders yet", "0 of 3")
}

func TestCollectLiveUpdateFromOtherClient(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startJoined(t, fb, run)

	// Someone else, e.g. on the web client, adds an order.
	other := subscribe(t, context.Background(), fb.client(), run.OrderId)
	fb.waitForConns(t, 2)
	other.Send(app.Order{Owner: "Web Wanda", Order: "Fish tacos"})

	waitForText(t, tm, "Web Wanda", "Fish tacos")
}

func TestCollectAddOrder(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startJoined(t, fb, run)

	// q must be typed into the order, not leave the screen.
	addOrder(tm, "quesadilla, queso fresco")
	waitForText(t, tm, "✓ Order sent", "quesadilla, queso fresco")

	want := app.Order{OrderId: run.OrderId, Owner: "ada", Order: "quesadilla, queso fresco"}
	if got := fb.receivedOrders(); len(got) != 1 || got[0] != want {
		t.Fatalf("server received %+v, want [%+v]", got, want)
	}

	// The name is kept for the next order.
	addOrder(tm, "Horchata")
	waitForText(t, tm, "Horchata")
	if got := fb.receivedOrders(); len(got) != 2 || got[1].Owner != "ada" || got[1].Order != "Horchata" {
		t.Fatalf("second order: server received %+v", got)
	}
}

func TestCollectBlankOrderNotSent(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startJoined(t, fb, run)

	addOrder(tm, "   ")
	waitForText(t, tm, "order is required")
	if got := fb.receivedOrders(); len(got) != 0 {
		t.Fatalf("a blank order must not be sent, server received %+v", got)
	}
}

func TestCollectRunFills(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{
		Owner: "Cy", Location: "Pho", MaxOrder: 2,
		Orders: []app.Order{{Owner: "Cy", Order: "Pho tai"}},
	})
	tm := startJoined(t, fb, run)

	addOrder(tm, "Banh mi")
	waitForText(t, tm, "✓ Order sent", "Ended", "Maximum number of orders reached for this run.")

	// With the form gone, q leaves the run.
	tm.Type("q")
	waitForText(t, tm, "Hi ada")
}

func TestCollectJoinFullRun(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{
		Owner: "Cy", Location: "Pho", MaxOrder: 1,
		Orders: []app.Order{{Owner: "Cy", Order: "Pho tai"}},
	})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "● live", "1 of 1", "Ended", "Maximum number of orders reached for this run.")

	// Going through the motions of adding an order sends nothing.
	addOrder(tm, "extra")
	if got := fb.receivedOrders(); len(got) != 0 {
		t.Fatalf("a full run must not accept orders, server received %+v", got)
	}
}

func TestCollectReconnectsAndCatchesUp(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 5})
	tm := startJoined(t, fb, run)

	// The connection drops, and an order arrives while the viewer is offline.
	fb.dropConnections()
	fb.appendOrder(run.OrderId, app.Order{Owner: "Missed", Order: "while offline"})
	waitForText(t, tm, "○ reconnecting")

	// The first retry is after a second; allow for it.
	waitForTextWithin(t, tm, 2*reconnectWait, "● live", "while offline")
	fb.waitForConns(t, 1)
}

func TestCollectRunGoneAfterServerRestart(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 5})
	tm := startJoined(t, fb, run)

	// A restart drops every connection and forgets every run.
	fb.deleteRun(run.OrderId)
	fb.dropConnections()

	waitForTextWithin(t, tm, 2*reconnectWait, "This run has closed or no longer exists", "r retry")
}

func TestCollectShowsTimeLeft(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3, ExpiresAt: time.Now().Add(2*time.Hour + 30*time.Second)})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "● live", "Closes", "in 2h 00m", "Add your order")
}

func TestCollectRunClosesWhileOpen(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3, ExpiresAt: time.Now().Add(2 * time.Second)})
	tm := startJoined(t, fb, run)

	// The countdown reaches zero and the form goes away.
	waitForTextWithin(t, tm, 4*time.Second, "This run is closed.", "Ended")

	// Going through the motions of adding an order sends nothing.
	addOrder(tm, "too late")
	if got := fb.receivedOrders(); len(got) != 0 {
		t.Fatalf("a closed run must not accept orders, server received %+v", got)
	}

	// With the form gone, q leaves the run.
	tm.Type("q")
	waitForText(t, tm, "Hi ada")
}

func TestCollectJoinClosedRun(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3, ExpiresAt: time.Now().Add(-time.Minute)})
	tm := startTUI(t, fb.client(), tui.ShareLinks{})

	joinRun(t, tm, run.OrderId)
	waitForText(t, tm, "● live", "Ended", "This run is closed.")

	addOrder(tm, "too late")
	if got := fb.receivedOrders(); len(got) != 0 {
		t.Fatalf("a closed run must not accept orders, server received %+v", got)
	}
}

func TestCollectLeaveClosesConnection(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Cy", Location: "Pho", MaxOrder: 3})
	tm := startJoined(t, fb, run)

	press(tm, tea.KeyEscape)
	waitForText(t, tm, "Hi ada")
	fb.waitForConns(t, 0)
}
