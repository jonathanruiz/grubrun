package app

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// HealthURL is where the healthcheck command looks for the server: inside
// the same container, so it checks this process and nothing in between.
const HealthURL = "http://127.0.0.1:8000/healthz"

// HandleHealthz answers GET /healthz with 200 "ok" while the server is
// serving requests.
func HandleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("ok\n"))
}

// HealthCheck calls url and returns an error unless it answers 200 within
// timeout. It backs `grubrun healthcheck`, which Docker runs because the
// distroless image has no curl or wget.
func HealthCheck(url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s returned %s", url, resp.Status)
	}
	return nil
}
