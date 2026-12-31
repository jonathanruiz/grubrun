package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"grubrun/app"
)

// startWSServer serves the pool's WebSocket handler from an httptest server
// that has the given read and write timeouts, and returns its ws:// URL.
func startWSServer(t *testing.T, pool *app.ConnectionPool, orders map[string]app.OrderRun, timeout time.Duration) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pool.HandleConnections(w, r, orders)
	}))
	srv.Config.ReadTimeout = timeout
	srv.Config.WriteTimeout = timeout
	srv.Start()
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// dialRawWS opens a WebSocket client connection to url and leaves every
// message, the initial snapshot included, for the caller to read.
func dialRawWS(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// dialWS opens a WebSocket client connection to url and reads past the
// snapshot the server sends on connect, so the next message is a broadcast.
func dialWS(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	conn := dialRawWS(t, url)
	readRuns(t, conn)
	conn.SetReadDeadline(time.Time{})
	return conn
}

// A new client is sent the current runs as soon as it connects, so it misses
// nothing between fetching a run and receiving broadcasts.
func TestWebSocketSendsSnapshotOnConnect(t *testing.T) {
	orders := newOrders()
	orders["abc12"] = app.OrderRun{
		OrderId:  "abc12",
		Owner:    "Alice",
		Location: "Taco Place",
		MaxOrder: 5,
		Orders:   []app.Order{{OrderId: "abc12", Owner: "Bob", Order: "Tacos"}},
	}

	conn := dialRawWS(t, startWSServer(t, app.NewConnectionPool(), orders, 0))

	got := readRuns(t, conn)
	run, ok := got["abc12"]
	if !ok {
		t.Fatalf("snapshot is missing the run: %+v", got)
	}
	if run.Location != "Taco Place" || len(run.Orders) != 1 {
		t.Fatalf("unexpected run in snapshot: %+v", run)
	}
}

// A WebSocket must outlive the HTTP server's read and write timeouts: they are
// meant for HTTP requests, and a hijacked connection otherwise inherits them.
func TestWebSocketOutlivesHTTPTimeouts(t *testing.T) {
	orders := newOrders()
	orders["abc12"] = app.OrderRun{OrderId: "abc12", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: inAnHour()}

	url := startWSServer(t, app.NewConnectionPool(), orders, 200*time.Millisecond)
	conn := dialWS(t, url)

	// Idle well past both timeouts before using the connection.
	time.Sleep(600 * time.Millisecond)

	if err := conn.WriteJSON(app.Order{OrderId: "abc12", Owner: "Bob", Order: "Tacos"}); err != nil {
		t.Fatalf("write after idling: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var got map[string]app.OrderRun
	if err := conn.ReadJSON(&got); err != nil {
		t.Fatalf("read broadcast after idling: %v", err)
	}
	if n := len(got["abc12"].Orders); n != 1 {
		t.Fatalf("expected 1 order in the broadcast, got %d", n)
	}
}

// fastPool returns a pool with short keepalive timings for tests.
func fastPool() *app.ConnectionPool {
	pool := app.NewConnectionPool()
	pool.PingPeriod = 50 * time.Millisecond
	pool.PongWait = 200 * time.Millisecond
	pool.WriteWait = 200 * time.Millisecond
	return pool
}

// A client that answers pings stays connected long past PongWait.
func TestWebSocketKeepsLiveClientConnected(t *testing.T) {
	orders := newOrders()
	orders["abc12"] = app.OrderRun{OrderId: "abc12", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: inAnHour()}

	url := startWSServer(t, fastPool(), orders, 0)
	conn := dialWS(t, url)

	// Reading is what makes the client answer pings, so keep a reader going
	// and hand its messages over on a channel.
	msgs := make(chan map[string]app.OrderRun, 1)
	errs := make(chan error, 1)
	go func() {
		for {
			var got map[string]app.OrderRun
			if err := conn.ReadJSON(&got); err != nil {
				errs <- err
				return
			}
			msgs <- got
		}
	}()

	time.Sleep(600 * time.Millisecond) // 3x PongWait

	if err := conn.WriteJSON(app.Order{OrderId: "abc12", Owner: "Bob", Order: "Tacos"}); err != nil {
		t.Fatalf("write after idling: %v", err)
	}
	select {
	case got := <-msgs:
		if n := len(got["abc12"].Orders); n != 1 {
			t.Fatalf("expected 1 order in the broadcast, got %d", n)
		}
	case err := <-errs:
		t.Fatalf("live client was disconnected: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("no broadcast received")
	}
}

// A client that never answers pings (a dead or stuck peer) is disconnected
// once PongWait passes.
func TestWebSocketDropsUnresponsiveClient(t *testing.T) {
	url := startWSServer(t, fastPool(), newOrders(), 0)
	conn := dialWS(t, url)

	// Don't read, so pings go unanswered.
	time.Sleep(600 * time.Millisecond)

	// The server should have closed the connection: reading now drains the
	// queued pings and then fails, well before our own deadline.
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
			t.Fatal("server kept the unresponsive client connected")
		}
		return
	}
}

// An oversized message closes only the sender's connection; other clients
// keep receiving broadcasts.
func TestWebSocketRejectsOversizedMessage(t *testing.T) {
	orders := newOrders()
	orders["abc12"] = app.OrderRun{OrderId: "abc12", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: inAnHour()}

	url := startWSServer(t, app.NewConnectionPool(), orders, 0)
	attacker := dialWS(t, url)
	viewer := dialWS(t, url)

	big := `{"orderId":"abc12","name":"Eve","order":"` + strings.Repeat("x", app.MaxMessageSize) + `"}`
	if err := attacker.WriteMessage(websocket.TextMessage, []byte(big)); err != nil {
		t.Fatalf("write oversized message: %v", err)
	}

	attacker.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := attacker.ReadMessage()
	if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Fatalf("expected close 1009 (message too big), got %v", err)
	}

	// The oversized order must not have been stored.
	if err := viewer.WriteJSON(app.Order{OrderId: "abc12", Owner: "Bob", Order: "Tacos"}); err != nil {
		t.Fatalf("viewer write: %v", err)
	}
	viewer.SetReadDeadline(time.Now().Add(2 * time.Second))
	var got map[string]app.OrderRun
	if err := viewer.ReadJSON(&got); err != nil {
		t.Fatalf("viewer was disconnected: %v", err)
	}
	if o := got["abc12"].Orders; len(o) != 1 || o[0].Owner != "Bob" {
		t.Fatalf("expected only Bob's order, got %+v", o)
	}
}

// readRuns reads the next broadcast, failing the test if none arrives.
func readRuns(t *testing.T, conn *websocket.Conn) map[string]app.OrderRun {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var got map[string]app.OrderRun
	if err := conn.ReadJSON(&got); err != nil {
		t.Fatalf("read broadcast: %v", err)
	}
	return got
}

// An invalid order is dropped without closing the connection.
func TestWebSocketDropsInvalidOrder(t *testing.T) {
	orders := newOrders()
	orders["abc12"] = app.OrderRun{OrderId: "abc12", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: inAnHour()}

	conn := dialWS(t, startWSServer(t, app.NewConnectionPool(), orders, 0))

	if err := conn.WriteJSON(app.Order{OrderId: "abc12", Owner: "Eve", Order: strings.Repeat("x", app.MaxOrderLength+1)}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := conn.WriteJSON(app.Order{OrderId: "abc12", Owner: " Bob ", Order: "Tacos"}); err != nil {
		t.Fatalf("write: %v", err)
	}

	// The only broadcast is for Bob's order, stored trimmed.
	got := readRuns(t, conn)
	if o := got["abc12"].Orders; len(o) != 1 || o[0].Owner != "Bob" {
		t.Fatalf("expected only Bob's order, got %+v", o)
	}
}

// Orders past a run's max are rejected, even when they race for the last
// slot from many connections at once.
func TestWebSocketRejectsOrdersWhenRunIsFull(t *testing.T) {
	const max = 3
	const senders = 10

	orders := newOrders()
	orders["abc12"] = app.OrderRun{OrderId: "abc12", Owner: "Alice", MaxOrder: max, Orders: []app.Order{}, ExpiresAt: inAnHour()}
	url := startWSServer(t, app.NewConnectionPool(), orders, 0)

	conns := make([]*websocket.Conn, senders)
	for i := range conns {
		conns[i] = dialWS(t, url)
	}
	for i, c := range conns {
		go c.WriteJSON(app.Order{OrderId: "abc12", Owner: "Bob", Order: "Taco " + string(rune('A'+i))})
	}

	// Each accepted order produces one broadcast to every client; read the
	// first client's until the run is full.
	var got map[string]app.OrderRun
	for i := 0; i < max; i++ {
		got = readRuns(t, conns[0])
	}
	if n := len(got["abc12"].Orders); n != max {
		t.Fatalf("expected %d orders, got %d", max, n)
	}

	// No further broadcast should follow: every other order was rejected.
	conns[0].SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var extra map[string]app.OrderRun
	if err := conns[0].ReadJSON(&extra); err == nil {
		t.Fatalf("got a broadcast past the max: %d orders", len(extra["abc12"].Orders))
	}
}

// Orders for a run whose time has run out are dropped without closing the
// connection.
func TestWebSocketRejectsOrdersWhenRunIsClosed(t *testing.T) {
	orders := newOrders()
	orders["shut1"] = app.OrderRun{OrderId: "shut1", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: time.Now().Add(-time.Minute)}
	orders["open1"] = app.OrderRun{OrderId: "open1", Owner: "Alice", MaxOrder: 5, Orders: []app.Order{}, ExpiresAt: inAnHour()}

	conn := dialWS(t, startWSServer(t, app.NewConnectionPool(), orders, 0))

	if err := conn.WriteJSON(app.Order{OrderId: "shut1", Owner: "Eve", Order: "Late tacos"}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := conn.WriteJSON(app.Order{OrderId: "open1", Owner: "Bob", Order: "Tacos"}); err != nil {
		t.Fatalf("write: %v", err)
	}

	// The only broadcast is for Bob's order on the open run.
	got := readRuns(t, conn)
	if o := got["shut1"].Orders; len(o) != 0 {
		t.Fatalf("expected no orders on the closed run, got %+v", o)
	}
	if o := got["open1"].Orders; len(o) != 1 || o[0].Owner != "Bob" {
		t.Fatalf("expected Bob's order on the open run, got %+v", o)
	}
}

func TestOrderRunIsClosed(t *testing.T) {
	expires := time.Date(2026, 12, 30, 18, 0, 0, 0, time.UTC)
	run := app.OrderRun{ExpiresAt: expires}
	if run.IsClosed(expires.Add(-time.Nanosecond)) {
		t.Error("run closed before its expiry")
	}
	if !run.IsClosed(expires) {
		t.Error("run still open at its expiry")
	}
}

// Browsers send an Origin header with the WebSocket handshake; only listed
// origins may connect. Non-browser clients send none and are allowed (the
// other WebSocket tests dial without one).
func TestWebSocketChecksOrigin(t *testing.T) {
	pool := app.NewConnectionPool()
	pool.Origins = app.ParseAllowedOrigins("http://localhost:8080")
	url := startWSServer(t, pool, newOrders(), 0)

	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {"http://localhost:8080"}})
	if err != nil {
		t.Fatalf("allowed origin was refused: %v", err)
	}
	conn.Close()

	_, resp, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {"https://evil.example"}})
	if err == nil {
		t.Fatal("expected a disallowed origin to be refused")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected status %d, got %v", http.StatusForbidden, resp)
	}
}
