package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"grubrun/app"
)

func TestPurgeExpired(t *testing.T) {
	now := time.Date(2026, 12, 30, 18, 0, 0, 0, time.UTC)
	grace := time.Hour

	orders := newOrders()
	orders["OPEN1"] = app.OrderRun{OrderId: "OPEN1", ExpiresAt: now.Add(time.Minute)}
	// Closed, but still inside the grace period: kept so people can see
	// the final list.
	orders["SHUT1"] = app.OrderRun{OrderId: "SHUT1", ExpiresAt: now.Add(-grace)}
	orders["GONE1"] = app.OrderRun{OrderId: "GONE1", ExpiresAt: now.Add(-grace - time.Second)}

	if n := app.PurgeExpired(orders, now, grace); n != 1 {
		t.Fatalf("expected 1 run purged, got %d", n)
	}
	if _, ok := orders["GONE1"]; ok {
		t.Error("run past its grace period was kept")
	}
	for _, id := range []string{"OPEN1", "SHUT1"} {
		if _, ok := orders[id]; !ok {
			t.Errorf("run %s was purged, got keys %v", id, keysOf(orders))
		}
	}
}

func TestStartJanitorPurgesUntilStopped(t *testing.T) {
	orders := newOrders()
	orders["GONE1"] = app.OrderRun{OrderId: "GONE1", ExpiresAt: time.Now().Add(-time.Minute)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.StartJanitor(ctx, orders, 10*time.Millisecond, 0)

	// The map is shared with the janitor, so look the run up through the
	// handler, which takes the same lock.
	exists := func() bool {
		req := httptest.NewRequest(http.MethodGet, "/api/getOrderRun?orderId=GONE1", nil)
		rec := httptest.NewRecorder()
		app.HandleGetOrderRun(rec, req, orders)
		return rec.Code != http.StatusNotFound
	}

	deadline := time.Now().Add(2 * time.Second)
	for exists() {
		if time.Now().After(deadline) {
			t.Fatal("janitor did not purge the expired run")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
