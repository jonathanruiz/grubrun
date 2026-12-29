package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"grubrun/app"
)

var testOrigins = app.ParseAllowedOrigins(app.DefaultAllowedOrigins)

// serveCORS runs one request through CorsMiddleware and reports whether the
// wrapped handler was reached.
func serveCORS(method, origin string) (*httptest.ResponseRecorder, bool) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(method, "/api/createOrder", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	app.CorsMiddleware(testOrigins, next).ServeHTTP(rec, req)
	return rec, called
}

func TestCorsMiddlewareAllowsListedOrigin(t *testing.T) {
	rec, called := serveCORS(http.MethodPost, "http://localhost:8080")

	if !called {
		t.Fatal("expected the wrapped handler to be called for an allowed origin")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8080" {
		t.Errorf("expected Access-Control-Allow-Origin to echo the origin, got %q", got)
	}
	if methods := rec.Header().Get("Access-Control-Allow-Methods"); methods != "GET, POST, OPTIONS" {
		t.Errorf("unexpected Access-Control-Allow-Methods: %q", methods)
	}
	if vary := rec.Header().Get("Vary"); vary != "Origin" {
		t.Errorf("expected Vary: Origin, got %q", vary)
	}
}

func TestCorsMiddlewareRefusesOtherOrigins(t *testing.T) {
	for _, origin := range []string{"https://evil.example", "http://localhost:8081", "null"} {
		rec, called := serveCORS(http.MethodPost, origin)
		if called {
			t.Errorf("%s: request reached the handler", origin)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: expected status %d, got %d", origin, http.StatusForbidden, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s: expected no Access-Control-Allow-Origin, got %q", origin, got)
		}
	}
}

// Non-browser clients (the SSH client, curl) send no Origin and aren't
// subject to CORS.
func TestCorsMiddlewareAllowsRequestsWithoutOrigin(t *testing.T) {
	rec, called := serveCORS(http.MethodPost, "")

	if !called {
		t.Fatal("expected a request without Origin to reach the handler")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Origin without an Origin, got %q", got)
	}
}

func TestCorsMiddlewareHandlesPreflight(t *testing.T) {
	rec, called := serveCORS(http.MethodOptions, "http://localhost:5173")

	if called {
		t.Error("preflight OPTIONS request should not reach the wrapped handler")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d for preflight, got %d", http.StatusNoContent, rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected Access-Control-Allow-Origin to echo the origin, got %q", got)
	}
}

func TestCorsMiddlewareRefusesPreflightFromOtherOrigins(t *testing.T) {
	rec, _ := serveCORS(http.MethodOptions, "https://evil.example")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestParseAllowedOrigins(t *testing.T) {
	origins := app.ParseAllowedOrigins(" https://GrubRun.example/ , ,http://localhost:8080")

	if len(origins) != 2 {
		t.Fatalf("expected 2 origins, got %v", origins)
	}
	for _, o := range []string{"https://grubrun.example", "https://GRUBRUN.example", "http://localhost:8080", ""} {
		if !origins.Allows(o) {
			t.Errorf("expected %q to be allowed", o)
		}
	}
	for _, o := range []string{"http://grubrun.example", "https://grubrun.example:8443", "https://evil.example"} {
		if origins.Allows(o) {
			t.Errorf("expected %q to be refused", o)
		}
	}
}
