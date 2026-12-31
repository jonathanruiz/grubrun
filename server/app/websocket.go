package app

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/charmbracelet/log"
	"github.com/gorilla/websocket"
)

type ConnectionPool struct {
	clients   map[*websocket.Conn]bool
	clientsMu sync.Mutex

	// A WebSocket has no deadlines of its own, so these keep dead or stuck
	// peers from holding a connection (and its goroutine) forever.

	// PingPeriod is how often each client is pinged. Browsers and the Go
	// WebSocket client answer pings automatically.
	PingPeriod time.Duration
	// PongWait is how long a client may go without answering a ping (or
	// sending a message) before it is disconnected. Must exceed PingPeriod.
	PongWait time.Duration
	// WriteWait is how long a single write may take, so one slow client
	// can't stall the broadcast to everyone else.
	WriteWait time.Duration

	// Origins are the browser origins allowed to connect. Connections
	// without an Origin header (non-browser clients) are always allowed.
	Origins AllowedOrigins
}

// NewConnectionPool returns a ConnectionPool with an initialized clients map
// and default keepalive timings.
func NewConnectionPool() *ConnectionPool {
	return &ConnectionPool{
		clients:    make(map[*websocket.Conn]bool),
		PingPeriod: 30 * time.Second,
		PongWait:   60 * time.Second,
		WriteWait:  10 * time.Second,
	}
}

// MaxMessageSize caps a single incoming WebSocket message. Clients only send
// one order at a time, which is far smaller. A bigger message closes that
// client's connection (close code 1009, message too big).
const MaxMessageSize = 4096

// upgrader returns the Upgrader that turns a normal HTTP connection into a
// WebSocket connection, refusing (403) browser origins not in pool.Origins.
// Without this, any website a user visits could open a WebSocket to the
// server from their browser.
func (pool *ConnectionPool) upgrader() *websocket.Upgrader {
	return &websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return pool.Origins.Allows(r.Header.Get("Origin"))
		},
	}
}

// HandleConnections handles WebSocket connections.
func (pool *ConnectionPool) HandleConnections(w http.ResponseWriter, r *http.Request, orders map[string]OrderRun) {
	// Upgrade initial GET request to a WebSocket
	ws, err := pool.upgrader().Upgrade(w, r, nil)
	if err != nil {
		// The upgrade failed, so ws is nil; bail out before using it.
		log.Error(err)
		return
	}

	log.Info("New WebSocket connection established")

	// Close the connection when the function returns
	defer ws.Close()

	// Send the client the current runs and register it for broadcasts in one
	// step. Holding ordersMu means no order can land between the snapshot and
	// the registration, so the client misses nothing; holding clientsMu keeps
	// this write from racing a broadcast's write to the same connection. The
	// locks are taken in the same order as HandleBroadcast.
	if err := pool.register(ws, orders); err != nil {
		log.Warn(err)
		return
	}

	// Stop broadcasting to this client once it has gone.
	defer func() {
		pool.clientsMu.Lock()
		delete(pool.clients, ws)
		pool.clientsMu.Unlock()
	}()

	// Refuse messages larger than any real order before they are buffered.
	ws.SetReadLimit(MaxMessageSize)

	// Drop the client if it neither sends anything nor answers a ping within
	// PongWait. Every pong pushes the deadline back.
	ws.SetReadDeadline(time.Now().Add(pool.PongWait))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(pool.PongWait))
	})

	// Ping the client until the read loop below exits. WriteControl is safe
	// to call alongside the broadcast's writes.
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(pool.PingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(pool.WriteWait)); err != nil {
					return
				}
			}
		}
	}()

	for {
		// Read in a new message as JSON and map it to a Message object
		messageType, message, err := ws.ReadMessage()
		if err != nil {
			log.Warn(err)
			break
		}

		log.Infof("Received a %v message: %s", messageType, message)

		// Parse the message into an Order object
		var order Order
		err = json.Unmarshal(message, &order)
		if err != nil {
			log.Warn(err)
			break
		}

		// Drop orders that break the field limits. Clients expect every
		// message from the server to be the runs map, so there is no error
		// reply: the order is skipped and the connection stays open.
		if err := order.Validate(); err != nil {
			log.Warn("rejected order", "run", order.OrderId, "err", err)
			continue
		}

		// Get the orders object from the orders map using the orderId as the key
		ordersMu.Lock()
		orderRuns, exists := orders[order.OrderId]
		if !exists {
			ordersMu.Unlock()
			http.Error(w, "Order not found", http.StatusNotFound)
			return
		}

		// Clients hide the order form once a run closes, but their clock
		// may be off, or the order may have been sent just before.
		if orderRuns.IsClosed(time.Now()) {
			ordersMu.Unlock()
			log.Warn("rejected order", "run", order.OrderId, "err", ErrRunClosed)
			continue
		}

		// Clients hide the order form once a run is full, but two people
		// can still send the last order at the same moment. Checking under
		// the lock lets exactly one of them in.
		if len(orderRuns.Orders) >= orderRuns.MaxOrder {
			ordersMu.Unlock()
			log.Warn("rejected order", "run", order.OrderId, "err", ErrRunFull)
			continue
		}

		// Append the new order to the Orders slice
		orderRuns.Orders = append(orderRuns.Orders, order)

		// Put the modified OrderRuns object back into the orders map
		orders[order.OrderId] = orderRuns
		ordersMu.Unlock()

		// Broadcast the updated orders to every connected client. This
		// includes the sender, so there is no need to write to ws separately.
		pool.HandleBroadcast(orders)
	}
}

// register writes the current orders to ws and adds it to the clients that
// receive broadcasts. See HandleConnections for why both happen under the
// locks.
func (pool *ConnectionPool) register(ws *websocket.Conn, orders map[string]OrderRun) error {
	ordersMu.RLock()
	defer ordersMu.RUnlock()

	pool.clientsMu.Lock()
	defer pool.clientsMu.Unlock()

	ws.SetWriteDeadline(time.Now().Add(pool.WriteWait))
	if err := ws.WriteJSON(orders); err != nil {
		return err
	}
	pool.clients[ws] = true
	return nil
}

// HandleBroadcast sends the current orders to every connected WebSocket client.
func (pool *ConnectionPool) HandleBroadcast(orders map[string]OrderRun) {
	ordersMu.RLock()
	defer ordersMu.RUnlock()

	pool.clientsMu.Lock()
	defer pool.clientsMu.Unlock()

	// Send it out to every client that is currently connected
	for client := range pool.clients {
		client.SetWriteDeadline(time.Now().Add(pool.WriteWait))
		err := client.WriteJSON(orders)
		if err != nil {
			log.Printf("error: %v", err)
			client.Close()
			delete(pool.clients, client)
		}
	}
}
