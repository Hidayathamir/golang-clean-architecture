package websocket

import "sync"

const clientSendBuffer = 64

type Client struct {
	UserID int64
	Send   chan []byte
	mu     sync.Mutex
	closed bool
}

func NewClient(userID int64) *Client {
	return &Client{
		UserID: userID,
		Send:   make(chan []byte, clientSendBuffer),
	}
}

func (c *Client) trySend(payload []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		select {
		case c.Send <- payload:
		default:
		}
	}
}

// Close stops delivery even when a sender still holds a client snapshot.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.Send)
	}
}
