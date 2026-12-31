// Package app contains the grubrun HTTP/WebSocket server logic. It is kept
// separate from package main so the handlers can be exercised by tests in the
// grubrun/server/tests package.
package app

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/charmbracelet/log"
)

// NewHTTPServer returns an http.Server for handler with timeouts set, so slow
// or stalled clients can't hold connections open indefinitely (Slowloris).
// They apply to plain HTTP requests only: a connection upgraded to a
// WebSocket has its deadlines cleared and uses ping/pong instead (see
// ConnectionPool).
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:    addr,
		Handler: handler,
		// Time allowed to send the request headers.
		ReadHeaderTimeout: 5 * time.Second,
		// Time allowed to read the whole request, body included.
		ReadTimeout: 10 * time.Second,
		// Time allowed to write the response.
		WriteTimeout: 10 * time.Second,
		// How long a keep-alive connection may sit idle between requests.
		IdleTimeout: 60 * time.Second,
		// Request headers larger than this are rejected.
		MaxHeaderBytes: 64 << 10,
	}
}

// Run wires up the routes and starts the HTTP server on port 8000. It blocks
// until the server exits.
func Run() {
	// Browser origins allowed to use the API and WebSocket.
	originList := os.Getenv("ALLOWED_ORIGINS")
	if originList == "" {
		originList = DefaultAllowedOrigins
	}
	origins := ParseAllowedOrigins(originList)

	// Initialize a new connection pool
	pool := NewConnectionPool()
	pool.Origins = origins

	// Stores the orders that have been created.
	var orders = make(map[string]OrderRun)

	// Delete runs once they have been closed for ExpiredRunGrace.
	StartJanitor(context.Background(), orders, JanitorInterval, ExpiredRunGrace)

	// Print a message to the console once the application starts
	log.Info("HTTP server started on port 8000", "allowed_origins", originList)

	// Configure websocket route
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		pool.HandleConnections(w, r, orders)
	})

	// Create an API post route that will generate a random string whenever /api/createOrder is called
	http.HandleFunc("/api/createOrder", func(w http.ResponseWriter, r *http.Request) {
		HandleCreateOrder(w, r, orders)
	})

	// Create an API get route that will return the orders map as a JSON object based on the orderId
	http.HandleFunc("/api/getOrderRun", func(w http.ResponseWriter, r *http.Request) {
		HandleGetOrderRun(w, r, orders)
	})

	// Liveness check for Docker (see HealthCheck)
	http.HandleFunc("/healthz", HandleHealthz)

	// Start the server on port 8000, wrapping all routes with the CORS
	// middleware, and log any errors
	server := NewHTTPServer(":8000", CorsMiddleware(origins, http.DefaultServeMux))
	log.Fatal(server.ListenAndServe())
}
