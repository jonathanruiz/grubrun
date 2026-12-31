package app

import (
	"context"
	"time"

	"github.com/charmbracelet/log"
)

// ExpiredRunGrace is how long a closed run stays readable, so people can
// still see the final list, before it is deleted.
const ExpiredRunGrace = time.Hour

// JanitorInterval is how often expired runs are looked for.
const JanitorInterval = time.Minute

// PurgeExpired deletes every run that expired more than grace before now and
// returns how many it deleted. Clients aren't told: they already show a run
// as closed from its expiresAt, and a deleted run reads as not found.
func PurgeExpired(orders map[string]OrderRun, now time.Time, grace time.Duration) int {
	cutoff := now.Add(-grace)

	ordersMu.Lock()
	defer ordersMu.Unlock()

	purged := 0
	for id, run := range orders {
		if run.ExpiresAt.Before(cutoff) {
			delete(orders, id)
			purged++
		}
	}
	return purged
}

// StartJanitor purges expired runs every interval until ctx is done, so
// memory doesn't grow with every run ever created.
func StartJanitor(ctx context.Context, orders map[string]OrderRun, interval, grace time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if n := PurgeExpired(orders, now, grace); n > 0 {
					log.Info("purged expired runs", "count", n)
				}
			}
		}
	}()
}
