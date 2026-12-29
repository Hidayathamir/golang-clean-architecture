package websocket

import (
	"sync"
	"time"
)

// Sender is the narrow surface usecases depend on to deliver a real-time
// notification, keeping them decoupled from the concrete hub.
type Sender interface {
	Send(userID int64, payload []byte)
}

var _ Sender = &Hub{}

type Hub struct {
	mu        sync.RWMutex
	clients   map[int64]map[*Client]struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[int64]map[*Client]struct{}),
		closed:  make(chan struct{}),
	}
}

func (h *Hub) Register(userID int64, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[userID] == nil {
		h.clients[userID] = make(map[*Client]struct{})
	}
	h.clients[userID][client] = struct{}{}
}

func (h *Hub) Unregister(userID int64, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set, ok := h.clients[userID]
	if !ok {
		return
	}
	delete(set, client)
	if len(set) == 0 {
		delete(h.clients, userID)
	}
}

func (h *Hub) Send(userID int64, payload []byte) {
	h.mu.RLock()
	set := h.clients[userID]
	targets := make([]*Client, 0, len(set))
	for client := range set {
		targets = append(targets, client)
	}
	h.mu.RUnlock()

	for _, client := range targets {
		client.trySend(payload)
	}
}

func (h *Hub) ConnectionCount(userID int64) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients[userID])
}

// Closed ends when the server stops.
func (h *Hub) Closed() <-chan struct{} {
	return h.closed
}

// Close asks every connection to end and waits up to budget until they are gone. It
// reports false when some connections are left.
func (h *Hub) Close(budget time.Duration) bool {
	h.closeOnce.Do(func() { close(h.closed) })
	deadline := time.Now().Add(budget)
	for h.isUsed() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true
}

func (h *Hub) isUsed() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients) > 0
}
