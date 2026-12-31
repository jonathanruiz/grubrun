package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/charmbracelet/log"
)

// MaxCreateOrderBody caps the size of a /api/createOrder request body. A run
// is a few short fields, so this leaves plenty of room while keeping a client
// from making the server buffer an arbitrarily large body.
const MaxCreateOrderBody = 16 << 10

// HandleCreateOrder handles the POST request to /api/createOrder.
func HandleCreateOrder(w http.ResponseWriter, r *http.Request, orders map[string]OrderRun) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	// Create a new OrderRun object
	var orderRun OrderRun

	// Read the JSON body and decode into an OrderRun object. Reading stops
	// with an error once the body passes MaxCreateOrderBody.
	r.Body = http.MaxBytesReader(w, r.Body, MaxCreateOrderBody)
	err := json.NewDecoder(r.Body).Decode(&orderRun)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := orderRun.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// A new run starts empty: orders only arrive over the WebSocket, where
	// they are validated. The empty slice serializes as [] rather than null.
	orderRun.Orders = []Order{}

	orderRun.CreatedAt = time.Now().UTC()
	orderRun.ExpiresAt = orderRun.CreatedAt.Add(time.Duration(orderRun.TTLMinutes) * time.Minute)

	// Assign a unique order id and store the run. Generating the id under the
	// lock and retrying on the rare chance of a collision keeps two concurrent
	// requests from being assigned the same id.
	ordersMu.Lock()
	for {
		orderRun.OrderId = GenerateRandomString()
		if _, exists := orders[orderRun.OrderId]; !exists {
			break
		}
	}
	orders[orderRun.OrderId] = orderRun
	ordersMu.Unlock()

	// Marshal the OrderRuns object into a JSON object
	jsonResponse, err := json.Marshal(orderRun)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Set the content type to application/json
	w.Header().Set("Content-Type", "application/json")

	// Send the JSON response back to the client
	w.Write(jsonResponse)
}

// HandleGetOrderRun handles the GET request to /api/getOrderRun.
func HandleGetOrderRun(w http.ResponseWriter, r *http.Request, orders map[string]OrderRun) {
	// Get the orderId from the query string
	orderId := r.URL.Query().Get("orderId")

	// Look up only the requested order run rather than returning the entire
	// orders map.
	ordersMu.RLock()
	orderRun, exists := orders[orderId]
	ordersMu.RUnlock()
	if !exists {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}

	// Marshal the order into a map keyed by orderId, which is the shape the
	// client expects (it indexes the response as data[orderId]).
	jsonResponse, err := json.Marshal(map[string]OrderRun{orderId: orderRun})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Set the content type to application/json
	w.Header().Set("Content-Type", "application/json")

	// Send the JSON response back to the client
	w.Write(jsonResponse)

	// Log the GET request
	log.Infof("GET request received on /api/getOrderRun: %s", orderId)
}
