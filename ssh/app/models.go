package app

import "time"

// These types mirror server/app/models.go and must keep the same JSON tags,
// since they are the wire format of the grubrun HTTP and WebSocket API. They
// are copied rather than imported so the SSH client stays an independent
// module that depends only on the API, the same way the web client does.

// OrderRun is a group order: who is running it, where from, and the orders
// collected so far.
type OrderRun struct {
	OrderId    string    `json:"orderId"`
	Owner      string    `json:"name"`
	Email      string    `json:"email"`
	Location   string    `json:"location"`
	MaxOrder   int       `json:"max"`
	Orders     []Order   `json:"orders"`
	TTLMinutes int       `json:"ttlMinutes,omitempty"`
	CreatedAt  time.Time `json:"createdAt,omitzero"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
}

// Order is one person's order within a run. OrderId is the id of the run it
// belongs to.
type Order struct {
	OrderId string `json:"orderId"`
	Owner   string `json:"name"`
	Order   string `json:"order"`
}

// IsClosed reports whether the run has stopped taking orders at now. It
// matches the server's check, so a closed run's form can be hidden before
// the server would drop the order.
func (r OrderRun) IsClosed(now time.Time) bool {
	return !now.Before(r.ExpiresAt)
}

// IsFull reports whether the run has reached its maximum number of orders.
// It matches the web client's maxReached check in OrderCollect.tsx.
func (r OrderRun) IsFull() bool {
	return len(r.Orders) >= r.MaxOrder
}
