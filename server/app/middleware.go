package app

import (
	"net/http"
	"strings"
)

// DefaultAllowedOrigins are the web client's origins in Docker (nginx on
// 8080) and in development (Vite on 5173). Set ALLOWED_ORIGINS to change them.
const DefaultAllowedOrigins = "http://localhost:8080,http://localhost:5173"

// AllowedOrigins is the set of browser origins allowed to call the API and
// open WebSockets, such as "http://localhost:8080".
type AllowedOrigins map[string]bool

// ParseAllowedOrigins reads a comma-separated list of origins. Entries are
// trimmed, lowercased and stripped of a trailing slash; blanks are skipped.
func ParseAllowedOrigins(list string) AllowedOrigins {
	origins := AllowedOrigins{}
	for _, o := range strings.Split(list, ",") {
		o = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(o)), "/")
		if o != "" {
			origins[o] = true
		}
	}
	return origins
}

// Allows reports whether a request with this Origin header may proceed.
// Requests without one come from non-browser clients (the SSH client, curl),
// which CORS doesn't apply to, so they are allowed.
func (a AllowedOrigins) Allows(origin string) bool {
	return origin == "" || a[strings.ToLower(origin)]
}

// CorsMiddleware lets the allowed origins call the API from the browser and
// answers their preflight OPTIONS requests. Requests from any other origin
// are refused with 403: CORS headers alone only stop a browser from reading
// the response, not the request (a cross-site form post) from running.
func CorsMiddleware(allowed AllowedOrigins, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The response depends on the Origin header; keep caches from
		// serving one origin's answer to another.
		w.Header().Add("Vary", "Origin")

		origin := r.Header.Get("Origin")
		if !allowed.Allows(origin) {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}

		// Answer the preflight request without hitting the route handlers.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
