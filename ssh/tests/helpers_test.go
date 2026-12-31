package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"grubrun-ssh/app"
)

// recvTimeout bounds how long a test waits for a WebSocket update.
const recvTimeout = 2 * time.Second

// fakeBackend is an in-process stand-in for the grubrun server. It speaks the
// same HTTP and WebSocket API, including the real server's quirks: run ids are
// assigned by the server, getOrderRun wraps the run in a map keyed by id, a new
// WebSocket is sent every run on connect, every broadcast carries every run,
// and an order for an unknown run drops the connection.
type fakeBackend struct {
	srv *httptest.Server

	mu       sync.Mutex
	runs     map[string]app.OrderRun
	nextID   int
	conns    map[*websocket.Conn]bool
	received []app.Order // orders received over the WebSocket, in order
	failCode int         // if non-zero, HTTP endpoints respond with this status
	failMsg  string
}

// newFakeBackend starts a fakeBackend that is shut down when the test ends.
func newFakeBackend(t *testing.T) *fakeBackend {
	t.Helper()
	fb := &fakeBackend{
		runs:  make(map[string]app.OrderRun),
		conns: make(map[*websocket.Conn]bool),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/createOrder", fb.handleCreate)
	mux.HandleFunc("/api/getOrderRun", fb.handleGet)
	mux.HandleFunc("/ws", fb.handleWS)
	fb.srv = httptest.NewServer(mux)

	t.Cleanup(func() {
		// Hijacked WebSocket connections aren't closed by srv.Close.
		fb.mu.Lock()
		for c := range fb.conns {
			c.Close()
		}
		fb.mu.Unlock()
		fb.srv.Close()
	})
	return fb
}

// URL is the backend's base URL, suitable for app.NewClient.
func (fb *fakeBackend) URL() string {
	return fb.srv.URL
}

// client returns an app.Client pointed at the backend.
func (fb *fakeBackend) client() *app.Client {
	return app.NewClient(fb.URL())
}

// addRun stores run under a new id and returns the stored copy.
func (fb *fakeBackend) addRun(run app.OrderRun) app.OrderRun {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return fb.addRunLocked(run)
}

func (fb *fakeBackend) addRunLocked(run app.OrderRun) app.OrderRun {
	fb.nextID++
	run.OrderId = fmt.Sprintf("RUN%02d", fb.nextID)
	if run.Orders == nil {
		run.Orders = []app.Order{}
	}
	// The real server always sets an expiry; default to an open run.
	if run.ExpiresAt.IsZero() {
		run.ExpiresAt = time.Now().Add(time.Hour)
	}
	fb.runs[run.OrderId] = run
	return run
}

// failHTTP makes every HTTP endpoint respond with status and msg, the way the
// real server reports errors with http.Error.
func (fb *fakeBackend) failHTTP(status int, msg string) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	fb.failCode, fb.failMsg = status, msg
}

// receivedOrders returns the orders the backend has received over WebSockets.
func (fb *fakeBackend) receivedOrders() []app.Order {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return append([]app.Order(nil), fb.received...)
}

// connCount returns the number of open WebSocket connections.
func (fb *fakeBackend) connCount() int {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return len(fb.conns)
}

// waitForConns blocks until the backend has n open WebSocket connections, so
// a test doesn't broadcast before its subscribers are registered.
func (fb *fakeBackend) waitForConns(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(recvTimeout)
	for fb.connCount() != n {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d WebSocket connections, have %d", n, fb.connCount())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// dropConnections closes every open WebSocket, as a network blip or a
// server restart would.
func (fb *fakeBackend) dropConnections() {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	for c := range fb.conns {
		c.Close()
		delete(fb.conns, c)
	}
}

// appendOrder adds an order to a run without broadcasting it, so connected
// clients only see it if they reload.
func (fb *fakeBackend) appendOrder(runID string, order app.Order) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	run := fb.runs[runID]
	order.OrderId = runID
	run.Orders = append(run.Orders, order)
	fb.runs[runID] = run
}

// setExpiry changes when a run closes.
func (fb *fakeBackend) setExpiry(runID string, expiresAt time.Time) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	run := fb.runs[runID]
	run.ExpiresAt = expiresAt
	fb.runs[runID] = run
}

// deleteRun removes a run, as a server restart does: runs live in memory.
func (fb *fakeBackend) deleteRun(runID string) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	delete(fb.runs, runID)
}

// broadcast sends every run to every connected client, as the real server
// does after any change.
func (fb *fakeBackend) broadcast() {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	fb.broadcastLocked()
}

func (fb *fakeBackend) broadcastLocked() {
	for c := range fb.conns {
		if err := c.WriteJSON(fb.runs); err != nil {
			c.Close()
			delete(fb.conns, c)
		}
	}
}

// failed writes the configured failure, if any, and reports whether it did.
func (fb *fakeBackend) failed(w http.ResponseWriter) bool {
	fb.mu.Lock()
	code, msg := fb.failCode, fb.failMsg
	fb.mu.Unlock()
	if code == 0 {
		return false
	}
	http.Error(w, msg, code)
	return true
}

func (fb *fakeBackend) handleCreate(w http.ResponseWriter, r *http.Request) {
	if fb.failed(w) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}
	var run app.OrderRun
	if err := json.NewDecoder(r.Body).Decode(&run); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Set the times the way the real server does.
	if run.TTLMinutes == 0 {
		run.TTLMinutes = 60
	}
	run.CreatedAt = time.Now().UTC()
	run.ExpiresAt = run.CreatedAt.Add(time.Duration(run.TTLMinutes) * time.Minute)
	created := fb.addRun(run)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(created)
}

func (fb *fakeBackend) handleGet(w http.ResponseWriter, r *http.Request) {
	if fb.failed(w) {
		return
	}
	id := r.URL.Query().Get("orderId")
	fb.mu.Lock()
	run, ok := fb.runs[id]
	fb.mu.Unlock()
	if !ok {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]app.OrderRun{id: run})
}

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

func (fb *fakeBackend) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	// Like the real server, send the current runs and register for
	// broadcasts in one step, so nothing lands in between.
	fb.mu.Lock()
	if err := conn.WriteJSON(fb.runs); err != nil {
		fb.mu.Unlock()
		conn.Close()
		return
	}
	fb.conns[conn] = true
	fb.mu.Unlock()

	defer func() {
		fb.mu.Lock()
		delete(fb.conns, conn)
		fb.mu.Unlock()
		conn.Close()
	}()

	for {
		var order app.Order
		if err := conn.ReadJSON(&order); err != nil {
			return
		}
		fb.mu.Lock()
		fb.received = append(fb.received, order)
		run, ok := fb.runs[order.OrderId]
		if !ok {
			// Like the real server, drop the connection on an unknown run.
			fb.mu.Unlock()
			return
		}
		run.Orders = append(run.Orders, order)
		fb.runs[order.OrderId] = run
		fb.broadcastLocked()
		fb.mu.Unlock()
	}
}

// recvUpdate waits for the next update on sub, failing the test on timeout or
// if the subscription ends.
func recvUpdate(t *testing.T, sub *app.Subscription) app.OrderRun {
	t.Helper()
	select {
	case run, ok := <-sub.Updates():
		if !ok {
			t.Fatalf("subscription ended unexpectedly: %v", sub.Err())
		}
		return run
	case <-time.After(recvTimeout):
		t.Fatal("timed out waiting for update")
		return app.OrderRun{}
	}
}

// expectNoUpdate fails the test if sub delivers an update within wait.
func expectNoUpdate(t *testing.T, sub *app.Subscription, wait time.Duration) {
	t.Helper()
	select {
	case run, ok := <-sub.Updates():
		if ok {
			t.Fatalf("unexpected update: %+v", run)
		}
		t.Fatalf("subscription ended unexpectedly: %v", sub.Err())
	case <-time.After(wait):
	}
}

// expectClosed waits for sub's Updates channel to close and returns Err.
func expectClosed(t *testing.T, sub *app.Subscription) error {
	t.Helper()
	deadline := time.After(recvTimeout)
	for {
		select {
		case _, ok := <-sub.Updates():
			if !ok {
				return sub.Err()
			}
		case <-deadline:
			t.Fatal("timed out waiting for subscription to end")
			return nil
		}
	}
}
