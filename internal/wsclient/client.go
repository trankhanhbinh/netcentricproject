package wsclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const writeTimeout = 5 * time.Second

type Event struct {
	Type      string `json:"type"`
	Room      string `json:"room,omitempty"`
	Sender    string `json:"sender,omitempty"`
	Text      string `json:"text,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
}

type clientRequest struct {
	Type string `json:"type"`
	Room string `json:"room,omitempty"`
	Text string `json:"text,omitempty"`
}

// Client manages one authenticated WebSocket discussion connection.
type Client struct {
	conn      *websocket.Conn
	writeMu   sync.Mutex
	stateMu   sync.RWMutex
	connected bool
	room      string
	closeOnce sync.Once
}

// Dial connects to a ws:// or wss:// URL using a Bearer authorization header.
func Dial(ctx context.Context, rawURL, token string) (*Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, errors.New("websocket url must use ws or wss scheme")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("jwt token is required")
	}

	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, rawURL, headers)
	if err != nil {
		return nil, fmt.Errorf("dial websocket: %w", err)
	}
	return &Client{conn: conn, connected: true}, nil
}

func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.setConnected(false)
	var err error
	c.closeOnce.Do(func() {
		if c.conn != nil {
			err = c.conn.Close()
		}
	})
	return err
}

func (c *Client) IsConnected() bool {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.connected
}

func (c *Client) CurrentRoom() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.room
}

func (c *Client) Join(room string) error {
	return c.writeJSON(clientRequest{Type: "join", Room: room})
}

func (c *Client) Leave(room string) error {
	return c.writeJSON(clientRequest{Type: "leave", Room: room})
}

func (c *Client) SendMessage(room, text string) error {
	return c.writeJSON(clientRequest{Type: "message", Room: room, Text: text})
}

// Run reads server events until cancellation or disconnect. Callbacks run on
// the caller goroutine; TUI callbacks must update widgets via QueueUpdateDraw.
func (c *Client) Run(ctx context.Context, onEvent func(Event), onState func(bool)) error {
	if onState != nil {
		onState(true)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = c.Close()
		case <-done:
		}
	}()

	defer func() {
		_ = c.Close()
		if onState != nil {
			onState(false)
		}
	}()

	for {
		var ev Event
		if err := c.conn.ReadJSON(&ev); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		c.updateRoom(ev)
		if onEvent != nil {
			onEvent(ev)
		}
	}
}

func (c *Client) writeJSON(req clientRequest) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if err := c.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	return c.conn.WriteJSON(req)
}

func (c *Client) setConnected(connected bool) {
	c.stateMu.Lock()
	c.connected = connected
	if !connected {
		c.room = ""
	}
	c.stateMu.Unlock()
}

func (c *Client) updateRoom(ev Event) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	switch ev.Type {
	case "joined":
		c.room = ev.Room
	case "left":
		if c.room == ev.Room {
			c.room = ""
		}
	}
}
