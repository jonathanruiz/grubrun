package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"grubrun-ssh/app"
)

// quietWait is how long a test waits to be sure no update arrives.
const quietWait = 200 * time.Millisecond

// subscribe opens a subscription that is closed when the test ends.
func subscribe(t *testing.T, ctx context.Context, c *app.Client, orderID string) *app.Subscription {
	t.Helper()
	sub, err := c.Subscribe(ctx, orderID)
	if err != nil {
		t.Fatalf("Subscribe(%q) error = %v", orderID, err)
	}
	t.Cleanup(func() { sub.Close() })
	return sub
}

func TestSubscribeSendAndReceive(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada", MaxOrder: 3})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)
	fb.waitForConns(t, 1)
	recvUpdate(t, sub) // the snapshot sent on connect

	// OrderId is deliberately left blank: Send fills it in.
	if err := sub.Send(app.Order{Owner: "Bo", Order: "al pastor"}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	got := recvUpdate(t, sub)
	if got.OrderId != run.OrderId {
		t.Fatalf("update for run %q, want %q", got.OrderId, run.OrderId)
	}
	want := app.Order{OrderId: run.OrderId, Owner: "Bo", Order: "al pastor"}
	if len(got.Orders) != 1 || got.Orders[0] != want {
		t.Fatalf("orders = %+v, want [%+v]", got.Orders, want)
	}

	received := fb.receivedOrders()
	if len(received) != 1 || received[0] != want {
		t.Fatalf("server received %+v, want [%+v]", received, want)
	}
}

func TestSubscribeAllSubscribersReceive(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada", MaxOrder: 3})
	c := fb.client()
	ctx := context.Background()
	sender := subscribe(t, ctx, c, run.OrderId)
	watcher := subscribe(t, ctx, c, run.OrderId)
	fb.waitForConns(t, 2)
	recvUpdate(t, sender) // the snapshots sent on connect
	recvUpdate(t, watcher)

	sender.Send(app.Order{Owner: "Bo", Order: "al pastor"})

	for name, sub := range map[string]*app.Subscription{"sender": sender, "watcher": watcher} {
		if got := recvUpdate(t, sub); len(got.Orders) != 1 {
			t.Errorf("%s got %d orders, want 1", name, len(got.Orders))
		}
	}
}

func TestSubscribeIgnoresOtherRuns(t *testing.T) {
	fb := newFakeBackend(t)
	runA := fb.addRun(app.OrderRun{Owner: "Ada"})
	runB := fb.addRun(app.OrderRun{Owner: "Bo"})
	c := fb.client()
	ctx := context.Background()
	subA := subscribe(t, ctx, c, runA.OrderId)
	subB := subscribe(t, ctx, c, runB.OrderId)
	fb.waitForConns(t, 2)

	// Each subscriber first gets the snapshot sent on connect, which
	// carries every run; B must pick out only its own.
	recvUpdate(t, subA)
	if got := recvUpdate(t, subB); got.OrderId != runB.OrderId {
		t.Fatalf("B got update for run %q, want only its own run %q", got.OrderId, runB.OrderId)
	}

	// After that, changes to A must not wake B.
	subA.Send(app.Order{Owner: "Cy", Order: "carnitas"})
	recvUpdate(t, subA)
	subA.Send(app.Order{Owner: "Di", Order: "asada"})
	recvUpdate(t, subA)
	expectNoUpdate(t, subB, quietWait)
}

func TestSubscribeDropsUnchangedBroadcasts(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)
	fb.waitForConns(t, 1)

	recvUpdate(t, sub) // the snapshot sent on connect is always delivered

	fb.broadcast()
	fb.broadcast()
	expectNoUpdate(t, sub, quietWait)

	sub.Send(app.Order{Owner: "Bo", Order: "al pastor"})
	if got := recvUpdate(t, sub); len(got.Orders) != 1 {
		t.Fatalf("a real change should still be delivered, got %+v", got)
	}
}

// A change to when the run closes is a change worth delivering.
func TestSubscribeDeliversExpiryChange(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada", ExpiresAt: time.Now().Add(time.Hour)})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)
	fb.waitForConns(t, 1)
	recvUpdate(t, sub)

	later := run.ExpiresAt.Add(30 * time.Minute)
	fb.setExpiry(run.OrderId, later)
	fb.broadcast()
	if got := recvUpdate(t, sub); !got.ExpiresAt.Equal(later) {
		t.Fatalf("expiresAt = %v, want %v", got.ExpiresAt, later)
	}
}

// The server sends every run on connect, so a subscriber sees its run's
// current state without waiting for a change.
func TestSubscribeReceivesSnapshotOnConnect(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada", Location: "Taqueria", MaxOrder: 3})
	fb.appendOrder(run.OrderId, app.Order{OrderId: run.OrderId, Owner: "Bo", Order: "al pastor"})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)

	got := recvUpdate(t, sub)
	if got.OrderId != run.OrderId || got.Location != "Taqueria" || len(got.Orders) != 1 {
		t.Fatalf("snapshot = %+v, want run %q with 1 order", got, run.OrderId)
	}
}

func TestSubscribeContextCancel(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	ctx, cancel := context.WithCancel(context.Background())
	sub := subscribe(t, ctx, fb.client(), run.OrderId)
	fb.waitForConns(t, 1)

	cancel()

	if err := expectClosed(t, sub); err != nil {
		t.Fatalf("Err() after cancel = %v, want nil", err)
	}
}

func TestSubscribeCloseIdempotent(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)

	sub.Close()
	sub.Close()

	if err := expectClosed(t, sub); err != nil {
		t.Fatalf("Err() after Close = %v, want nil", err)
	}
}

func TestSubscribeCloseWithUnreadUpdates(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	sub := subscribe(t, context.Background(), fb.client(), run.OrderId)
	fb.waitForConns(t, 1)

	// Send more changes than the update buffer holds without reading, so the
	// reader ends up blocked trying to deliver one more.
	updates := sub.Updates()
	for i := 0; i < cap(updates)+10; i++ {
		sub.Send(app.Order{Owner: "Bo", Order: "taco"})
	}
	deadline := time.Now().Add(recvTimeout)
	for len(updates) < cap(updates) {
		if time.Now().After(deadline) {
			t.Fatalf("update buffer never filled: %d/%d", len(updates), cap(updates))
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Close without draining. The reader must give up its pending send and
	// end the subscription on its own, rather than stay blocked until
	// someone reads.
	sub.Close()
	time.Sleep(quietWait)

	buffered := len(updates)
	for i := 0; i < buffered; i++ {
		<-updates
	}
	select {
	case run, ok := <-updates:
		if ok {
			t.Fatalf("got an update after Close beyond the %d already buffered (%d orders): reader was still blocked", buffered, len(run.Orders))
		}
	case <-time.After(recvTimeout):
		t.Fatal("subscription never ended after Close")
	}
}

func TestSubscribeUnknownRunDropsConnection(t *testing.T) {
	fb := newFakeBackend(t)
	sub := subscribe(t, context.Background(), fb.client(), "NOPE1")
	fb.waitForConns(t, 1)

	sub.Send(app.Order{Owner: "Bo", Order: "al pastor"})

	err := expectClosed(t, sub)
	if err == nil || !strings.Contains(err.Error(), "connection lost") {
		t.Fatalf("Err() = %v, want a connection lost error", err)
	}
}

func TestSubscribeServerDown(t *testing.T) {
	fb := newFakeBackend(t)
	url := fb.URL()
	fb.srv.Close()

	if _, err := app.NewClient(url).Subscribe(context.Background(), "ABCDE"); err == nil {
		t.Fatal("expected an error connecting to a stopped server")
	}
}

func TestSubscribeUnsupportedScheme(t *testing.T) {
	_, err := app.NewClient("ftp://example.com").Subscribe(context.Background(), "ABCDE")
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("error = %v, want an unsupported scheme error", err)
	}
}

func TestSubscribeTrailingSlashBaseURL(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	sub := subscribe(t, context.Background(), app.NewClient(fb.URL()+"/"), run.OrderId)
	fb.waitForConns(t, 1)

	sub.Send(app.Order{Owner: "Bo", Order: "al pastor"})
	recvUpdate(t, sub)
}
