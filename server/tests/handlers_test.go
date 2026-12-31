package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"grubrun/app"
)

func TestHandleCreateOrder(t *testing.T) {
	orders := newOrders()

	body := `{"name":"Alice","email":"alice@example.com","location":"Taco Place","max":5}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var got app.OrderRun
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(got.OrderId) != 5 {
		t.Errorf("expected a 5-character orderId, got %q", got.OrderId)
	}
	if got.Owner != "Alice" {
		t.Errorf("expected owner Alice, got %q", got.Owner)
	}
	if got.MaxOrder != 5 {
		t.Errorf("expected max 5, got %d", got.MaxOrder)
	}

	// The run should have been stored in the orders map under its generated id.
	stored, exists := orders[got.OrderId]
	if !exists {
		t.Fatalf("created order %q was not stored in the orders map", got.OrderId)
	}
	if stored.Owner != "Alice" {
		t.Errorf("stored owner mismatch: got %q", stored.Owner)
	}
}

func TestHandleCreateOrderSetsExpiry(t *testing.T) {
	cases := []struct {
		name    string
		ttl     string // JSON fragment, empty for none
		wantTTL time.Duration
	}{
		{"default", "", app.DefaultTTLMinutes * time.Minute},
		{"chosen", `,"ttlMinutes":137`, 137 * time.Minute},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			orders := newOrders()
			// Times the client sends are ignored.
			body := `{"name":"Alice","email":"alice@example.com","location":"Taco Place","max":5,` +
				`"expiresAt":"2099-01-01T00:00:00Z"` + c.ttl + `}`
			req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
			rec := httptest.NewRecorder()

			before := time.Now()
			app.HandleCreateOrder(rec, req, orders)
			after := time.Now()

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
			}
			var got app.OrderRun
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}
			if got.CreatedAt.Before(before.Truncate(time.Second)) || got.CreatedAt.After(after) {
				t.Errorf("createdAt %v is not between %v and %v", got.CreatedAt, before, after)
			}
			if d := got.ExpiresAt.Sub(got.CreatedAt); d != c.wantTTL {
				t.Errorf("expected expiresAt %v after createdAt, got %v", c.wantTTL, d)
			}
			// Sent as UTC, so clients don't depend on the server's zone.
			if got.ExpiresAt.Location() != time.UTC {
				t.Errorf("expected expiresAt in UTC, got: %s", rec.Body.String())
			}
			if stored := orders[got.OrderId]; !stored.ExpiresAt.Equal(got.ExpiresAt) {
				t.Errorf("stored expiresAt %v, want %v", stored.ExpiresAt, got.ExpiresAt)
			}
		})
	}
}

func TestHandleCreateOrderRejectsInvalidTTL(t *testing.T) {
	orders := newOrders()

	body := `{"name":"Alice","email":"alice@example.com","location":"Taco Place","max":5,"ttlMinutes":1441}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ttlMinutes") {
		t.Errorf("expected the error to name the field, got %q", rec.Body.String())
	}
	if len(orders) != 0 {
		t.Errorf("expected no orders to be created, got %d", len(orders))
	}
}

func TestHandleCreateOrderSerializesEmptyOrdersAsArray(t *testing.T) {
	orders := newOrders()

	body := `{"name":"Bob","email":"bob@example.com","location":"Pizza","max":3}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	// A run with no orders must serialize "orders":[] and not "orders":null,
	// which the client relies on.
	if !strings.Contains(rec.Body.String(), `"orders":[]`) {
		t.Errorf("expected empty orders to serialize as [], got: %s", rec.Body.String())
	}
}

func TestHandleCreateOrderRejectsNonPost(t *testing.T) {
	orders := newOrders()

	req := httptest.NewRequest(http.MethodGet, "/api/createOrder", nil)
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
	}
	if len(orders) != 0 {
		t.Errorf("expected no orders to be created, got %d", len(orders))
	}
}

func TestHandleCreateOrderRejectsInvalidJSON(t *testing.T) {
	orders := newOrders()

	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader("{not valid json"))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
	if len(orders) != 0 {
		t.Errorf("expected no orders to be created, got %d", len(orders))
	}
}

func TestHandleGetOrderRun(t *testing.T) {
	orders := newOrders()
	orders["ABC12"] = app.OrderRun{
		OrderId:  "ABC12",
		Owner:    "Alice",
		Email:    "alice@example.com",
		Location: "Taco Place",
		MaxOrder: 5,
		Orders:   []app.Order{},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/getOrderRun?orderId=ABC12", nil)
	rec := httptest.NewRecorder()

	app.HandleGetOrderRun(rec, req, orders)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	// The response is shaped as a map keyed by orderId (data[orderId]).
	var got map[string]app.OrderRun
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	run, ok := got["ABC12"]
	if !ok {
		t.Fatalf("expected response keyed by orderId ABC12, got keys %v", keysOf(got))
	}
	if run.Owner != "Alice" {
		t.Errorf("expected owner Alice, got %q", run.Owner)
	}
}

func TestHandleGetOrderRunNotFound(t *testing.T) {
	orders := newOrders()

	req := httptest.NewRequest(http.MethodGet, "/api/getOrderRun?orderId=NOPE1", nil)
	rec := httptest.NewRecorder()

	app.HandleGetOrderRun(rec, req, orders)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
}

func TestHandleCreateOrderRejectsOversizedBody(t *testing.T) {
	orders := newOrders()

	// Valid JSON, but far over the limit: a 1 MB location.
	body := `{"name":"Alice","location":"` + strings.Repeat("x", 1<<20) + `","max":5}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got %d", http.StatusRequestEntityTooLarge, rec.Code)
	}
	if len(orders) != 0 {
		t.Errorf("expected no orders to be created, got %d", len(orders))
	}
}

func TestHandleCreateOrderRejectsInvalidFields(t *testing.T) {
	orders := newOrders()

	body := `{"name":"","email":"alice@example.com","location":"Taco Place","max":5}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "name is required") {
		t.Errorf("expected the error to name the field, got %q", rec.Body.String())
	}
	if len(orders) != 0 {
		t.Errorf("expected no orders to be created, got %d", len(orders))
	}
}

func TestHandleCreateOrderIgnoresSuppliedOrders(t *testing.T) {
	orders := newOrders()

	// Orders must arrive over the WebSocket, where they are validated, not
	// be smuggled in with the run.
	body := `{"name":"Alice","email":"alice@example.com","location":"Taco Place","max":5,` +
		`"orders":[{"name":"Eve","order":"anything"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/createOrder", strings.NewReader(body))
	rec := httptest.NewRecorder()

	app.HandleCreateOrder(rec, req, orders)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	for id, run := range orders {
		if len(run.Orders) != 0 {
			t.Fatalf("run %s was created with %d orders, want 0", id, len(run.Orders))
		}
	}
}
