package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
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
