package websocket

import "sync"

const clientSendBuffer = 64

type Client struct {
	UserID int64
	Send   chan []byte
	once   sync.Once
}

func NewClient(userID int64) *Client {
	return &Client{
		UserID: userID,
		Send:   make(chan []byte, clientSendBuffer),
	}
}

// The reason Close makes the client's send channel safe to abandon; it is idempotent so is because
// both the reader and writer loop can call it.
func (c *Client) Close() {
	c.once.Do(func() {
		close(c.Send)
	})
}
