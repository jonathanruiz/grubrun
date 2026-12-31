package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ErrRunNotFound is returned when the server has no order run with the
// requested id.
var ErrRunNotFound = errors.New("order run not found")

// requestTimeout bounds each HTTP request to the backend.
const requestTimeout = 10 * time.Second

// Client talks to the grubrun backend over the same HTTP and WebSocket API
// the web client uses.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient returns a Client for the backend at baseURL, e.g.
// "http://localhost:8000".
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: requestTimeout},
	}
}

// CreateOrderRun creates a new order run and returns it with the id the
// server assigned. Any OrderId or Orders set on run are ignored by the server.
func (c *Client) CreateOrderRun(ctx context.Context, run OrderRun) (OrderRun, error) {
	body, err := json.Marshal(run)
	if err != nil {
		return OrderRun{}, fmt.Errorf("encode order run: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/createOrder", bytes.NewReader(body))
	if err != nil {
		return OrderRun{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	var created OrderRun
	if err := c.do(req, &created); err != nil {
		return OrderRun{}, fmt.Errorf("create order run: %w", err)
	}
	return created, nil
}

// GetOrderRun fetches the order run with the given id. It returns
// ErrRunNotFound if the server has no such run.
func (c *Client) GetOrderRun(ctx context.Context, orderID string) (OrderRun, error) {
	u := c.baseURL + "/api/getOrderRun?" + url.Values{"orderId": {orderID}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return OrderRun{}, err
	}

	// The server responds with a map keyed by orderId: {"<id>": {...}}.
	var runs map[string]OrderRun
	if err := c.do(req, &runs); err != nil {
		return OrderRun{}, fmt.Errorf("get order run %q: %w", orderID, err)
	}
	run, ok := runs[orderID]
	if !ok {
		return OrderRun{}, fmt.Errorf("get order run %q: %w", orderID, ErrRunNotFound)
	}
	return run, nil
}

// do sends req and decodes a successful JSON response into out. A 404 maps to
// ErrRunNotFound; any other non-2xx status becomes an error carrying the
// server's message.
func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrRunNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("server returned %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// Subscription is a live WebSocket connection to the backend, scoped to one
// order run. The server broadcasts every run whenever any run changes;
// Subscription filters those down to its own run and drops broadcasts that
// leave it unchanged.
type Subscription struct {
	orderID string
	conn    *websocket.Conn
	updates chan OrderRun

	done      chan struct{} // closed by Close; unblocks readLoop's sends
	closeOnce sync.Once

	writeMu sync.Mutex // gorilla/websocket allows one concurrent writer

	errMu sync.Mutex
	err   error
}

// Subscribe opens a WebSocket to the backend and returns a Subscription for
// orderID. The server sends every run on connect, so the first update is the
// run's current state if it exists. Callers should still call GetOrderRun
// after Subscribe: it reports a run that doesn't exist (ErrRunNotFound), which
// the subscription can't, since it skips broadcasts without its run. The
// subscription ends when ctx is cancelled, Close is called, or the connection
// drops.
func (c *Client) Subscribe(ctx context.Context, orderID string) (*Subscription, error) {
	wsURL, err := c.wsURL()
	if err != nil {
		return nil, err
	}

	dialCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(dialCtx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", wsURL, err)
	}

	sub := &Subscription{
		orderID: orderID,
		conn:    conn,
		updates: make(chan OrderRun, 16),
		done:    make(chan struct{}),
	}
	go sub.readLoop()

	// Tie the subscription's lifetime to ctx.
	go func() {
		select {
		case <-ctx.Done():
			sub.Close()
		case <-sub.done:
		}
	}()

	return sub, nil
}

// Updates delivers the latest state of the run each time the server
// broadcasts a change to it. The channel is closed when the subscription
// ends; check Err for the reason.
func (s *Subscription) Updates() <-chan OrderRun {
	return s.updates
}

// Send adds an order to the run. The server appends it and broadcasts the
// result, which arrives on Updates like any other change. OrderId is set to
// the subscription's run.
func (s *Subscription) Send(order Order) error {
	order.OrderId = s.orderID
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.conn.WriteJSON(order); err != nil {
		return fmt.Errorf("send order: %w", err)
	}
	return nil
}

// Close ends the subscription. It is safe to call more than once.
func (s *Subscription) Close() error {
	var err error
	s.closeOnce.Do(func() {
		close(s.done)
		err = s.conn.Close()
	})
	return err
}

// Err returns why the subscription ended, or nil if it is still open or was
// closed normally.
func (s *Subscription) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.err
}

// readLoop decodes broadcasts until the connection ends, forwarding this
// subscription's run whenever it differs from the last one forwarded.
func (s *Subscription) readLoop() {
	defer close(s.updates)
	var last *OrderRun
	for {
		var runs map[string]OrderRun
		if err := s.conn.ReadJSON(&runs); err != nil {
			if !isClosedErr(err) {
				s.errMu.Lock()
				s.err = fmt.Errorf("connection lost: %w", err)
				s.errMu.Unlock()
			}
			return
		}
		run, ok := runs[s.orderID]
		if !ok || (last != nil && sameRun(*last, run)) {
			continue
		}
		last = &run
		select {
		case s.updates <- run:
		case <-s.done:
			return
		}
	}
}

// sameRun reports whether a and b are identical.
func sameRun(a, b OrderRun) bool {
	return a.OrderId == b.OrderId && a.Owner == b.Owner && a.Email == b.Email &&
		a.Location == b.Location && a.MaxOrder == b.MaxOrder &&
		a.ExpiresAt.Equal(b.ExpiresAt) &&
		slices.Equal(a.Orders, b.Orders)
}

// isClosedErr reports whether err just means the connection was closed on
// purpose, by us or by a normal close from the server.
func isClosedErr(err error) bool {
	return errors.Is(err, net.ErrClosed) ||
		websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway)
}

// wsURL turns the HTTP base URL into the WebSocket endpoint, e.g.
// http://host:8000 -> ws://host:8000/ws.
func (c *Client) wsURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse API URL: %w", err)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("unsupported API URL scheme %q", u.Scheme)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/ws"
	return u.String(), nil
}
