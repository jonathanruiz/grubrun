package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"grubrun/app"
)

func TestHandleHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	app.HandleHealthz(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if body := rec.Body.String(); body != "ok\n" {
		t.Errorf("expected body %q, got %q", "ok\n", body)
	}
}

func TestHandleHealthzRejectsPost(t *testing.T) {
	rec := httptest.NewRecorder()
	app.HandleHealthz(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
	}
}

func TestHealthCheck(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(app.HandleHealthz))
	t.Cleanup(healthy.Close)
	if err := app.HealthCheck(healthy.URL, time.Second); err != nil {
		t.Errorf("healthy server: unexpected error: %v", err)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(failing.Close)
	if err := app.HealthCheck(failing.URL, time.Second); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("failing server: expected a 503 error, got %v", err)
	}

	hanging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(hanging.Close)
	start := time.Now()
	if err := app.HealthCheck(hanging.URL, 200*time.Millisecond); err == nil {
		t.Error("hanging server: expected a timeout error")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("hanging server: took %v, expected to give up after the timeout", elapsed)
	}

	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	if err := app.HealthCheck(url, time.Second); err == nil {
		t.Error("stopped server: expected a connection error")
	}
}
