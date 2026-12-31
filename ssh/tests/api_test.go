package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"grubrun-ssh/app"
)

func TestCreateOrderRun(t *testing.T) {
	fb := newFakeBackend(t)

	created, err := fb.client().CreateOrderRun(context.Background(), app.OrderRun{
		Owner:    "Ada",
		Email:    "ada@example.com",
		Location: "Taqueria",
		MaxOrder: 5,
	})
	if err != nil {
		t.Fatalf("CreateOrderRun() error = %v", err)
	}

	if created.OrderId == "" {
		t.Fatal("expected the server to assign an OrderId")
	}
	if created.Owner != "Ada" || created.Email != "ada@example.com" ||
		created.Location != "Taqueria" || created.MaxOrder != 5 {
		t.Fatalf("created run has wrong fields: %+v", created)
	}
	if created.Orders == nil || len(created.Orders) != 0 {
		t.Fatalf("expected an empty, non-nil Orders slice, got %#v", created.Orders)
	}
}

func TestCreateOrderRunReturnsExpiry(t *testing.T) {
	fb := newFakeBackend(t)

	created, err := fb.client().CreateOrderRun(context.Background(), app.OrderRun{
		Owner: "Ada", Email: "ada@example.com", Location: "Taqueria", MaxOrder: 5, TTLMinutes: 15,
	})
	if err != nil {
		t.Fatalf("CreateOrderRun() error = %v", err)
	}
	if d := created.ExpiresAt.Sub(created.CreatedAt); d != 15*time.Minute {
		t.Fatalf("expiresAt is %v after createdAt, want 15m", d)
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

func TestCreateOrderRunSendsServerJSON(t *testing.T) {
	// Capture the raw request to check the wire format matches what
	// server/app/models.go decodes.
	var gotMethod, gotContentType string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(app.OrderRun{OrderId: "ABCDE"})
	}))
	t.Cleanup(srv.Close)

	_, err := app.NewClient(srv.URL).CreateOrderRun(context.Background(), app.OrderRun{
		Owner: "Ada", Email: "ada@example.com", Location: "Taqueria", MaxOrder: 5, TTLMinutes: 30,
	})
	if err != nil {
		t.Fatalf("CreateOrderRun() error = %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	want := map[string]any{"name": "Ada", "email": "ada@example.com", "location": "Taqueria", "max": float64(5), "ttlMinutes": float64(30)}
	for k, v := range want {
		if gotBody[k] != v {
			t.Errorf("body[%q] = %v, want %v (body: %v)", k, gotBody[k], v, gotBody)
		}
	}
	// The server sets the times; a create request doesn't send zero ones.
	for _, k := range []string{"createdAt", "expiresAt"} {
		if _, ok := gotBody[k]; ok {
			t.Errorf("body has %q, want it left out (body: %v)", k, gotBody)
		}
	}
}

func TestGetOrderRun(t *testing.T) {
	fb := newFakeBackend(t)
	seeded := fb.addRun(app.OrderRun{
		Owner:    "Ada",
		Location: "Taqueria",
		MaxOrder: 3,
		Orders:   []app.Order{{Owner: "Bo", Order: "al pastor"}},
	})
	fb.addRun(app.OrderRun{Owner: "Someone else"})

	got, err := fb.client().GetOrderRun(context.Background(), seeded.OrderId)
	if err != nil {
		t.Fatalf("GetOrderRun() error = %v", err)
	}

	if got.OrderId != seeded.OrderId || got.Owner != "Ada" || got.MaxOrder != 3 {
		t.Fatalf("got wrong run: %+v", got)
	}
	if len(got.Orders) != 1 || got.Orders[0].Order != "al pastor" {
		t.Fatalf("got wrong orders: %+v", got.Orders)
	}
}

func TestGetOrderRunNotFound(t *testing.T) {
	fb := newFakeBackend(t)

	_, err := fb.client().GetOrderRun(context.Background(), "NOPE1")
	if !errors.Is(err, app.ErrRunNotFound) {
		t.Fatalf("GetOrderRun() error = %v, want ErrRunNotFound", err)
	}
}

func TestGetOrderRunEscapesID(t *testing.T) {
	// A user-typed id must not be able to inject extra query parameters.
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("orderId")
		http.Error(w, "Order not found", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	app.NewClient(srv.URL).GetOrderRun(context.Background(), "AB&x=1")

	if gotID != "AB&x=1" {
		t.Fatalf("server saw orderId %q, want %q", gotID, "AB&x=1")
	}
}

func TestHTTPServerErrors(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})
	fb.failHTTP(http.StatusInternalServerError, "database on fire")
	c := fb.client()
	ctx := context.Background()

	_, createErr := c.CreateOrderRun(ctx, app.OrderRun{Owner: "Ada"})
	_, getErr := c.GetOrderRun(ctx, run.OrderId)

	for name, err := range map[string]error{"CreateOrderRun": createErr, "GetOrderRun": getErr} {
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if errors.Is(err, app.ErrRunNotFound) {
			t.Errorf("%s: a 500 must not be reported as ErrRunNotFound: %v", name, err)
		}
		if !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "database on fire") {
			t.Errorf("%s: error should carry the status and server message, got %v", name, err)
		}
	}
}

func TestHTTPBadJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	t.Cleanup(srv.Close)

	_, err := app.NewClient(srv.URL).GetOrderRun(context.Background(), "ABCDE")
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("expected a decode error, got %v", err)
	}
}

func TestHTTPTrailingSlashBaseURL(t *testing.T) {
	fb := newFakeBackend(t)
	run := fb.addRun(app.OrderRun{Owner: "Ada"})

	_, err := app.NewClient(fb.URL()+"/").GetOrderRun(context.Background(), run.OrderId)
	if err != nil {
		t.Fatalf("GetOrderRun() with trailing slash base URL error = %v", err)
	}
}

func TestHTTPContextCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := app.NewClient(srv.URL).GetOrderRun(ctx, "ABCDE")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("request took %v, should have stopped at the context deadline", elapsed)
	}
}
