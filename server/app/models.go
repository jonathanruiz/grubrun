package app

import (
	"sync"
	"time"
)

// ordersMu guards the shared orders map, which is accessed concurrently by
// the HTTP handlers and every WebSocket goroutine.
var ordersMu sync.RWMutex

type OrderRun struct {
	OrderId    string    `json:"orderId"`
	Owner      string    `json:"name"`
	Email      string    `json:"email"`
	Location   string    `json:"location"`
	MaxOrder   int       `json:"max"`
	Orders     []Order   `json:"orders"`
	TTLMinutes int       `json:"ttlMinutes,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

func (r OrderRun) IsClosed(now time.Time) bool {
	return !now.Before(r.ExpiresAt)
}

type Order struct {
	OrderId string `json:"orderId"`
	Owner   string `json:"name"`
	Order   string `json:"order"`
}
