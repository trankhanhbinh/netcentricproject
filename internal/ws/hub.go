package ws

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

type actionKind int

const (
	actionMessage actionKind = iota
	actionInvalidJSON
)

type action struct {
	client *Client
	kind   actionKind
	msg    ClientMessage
}

type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	username  string
	room      string
	send      chan []byte
	closeOnce sync.Once
}

func (c *Client) closeConn() {
	c.closeOnce.Do(func() {
		_ = c.conn.Close()
	})
}

// Hub owns connection and room state on its Run goroutine.
type Hub struct {
	register   chan *Client
	unregister chan *Client
	actions    chan action
	done       chan struct{}
	clients    map[*Client]struct{}
	rooms      map[string]map[*Client]struct{}
}

// NewHub constructs a Hub ready to run.
func NewHub() *Hub {
	return &Hub{
		register:   make(chan *Client),
		unregister: make(chan *Client),
		actions:    make(chan action),
		done:       make(chan struct{}),
		clients:    make(map[*Client]struct{}),
		rooms:      make(map[string]map[*Client]struct{}),
	}
}

// Run processes Hub events until ctx is canceled, then closes client send queues.
func (h *Hub) Run(ctx context.Context) {
	defer func() {
		for c := range h.clients {
			h.removeClient(c)
		}
		close(h.done)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case c := <-h.register:
			h.clients[c] = struct{}{}
		case c := <-h.unregister:
			h.removeClient(c)
		case act := <-h.actions:
			if _, ok := h.clients[act.client]; !ok {
				continue
			}
			if act.kind == actionInvalidJSON {
				h.sendError(act.client, ErrCodeInvalidJSON, "invalid JSON payload")
				continue
			}
			h.handleAction(act.client, act.msg)
		}
	}
}

func (h *Hub) Register(c *Client) bool {
	select {
	case h.register <- c:
		return true
	case <-h.done:
		return false
	}
}

func (h *Hub) Unregister(c *Client) {
	select {
	case h.unregister <- c:
	case <-h.done:
	}
}

func (h *Hub) submit(act action) bool {
	select {
	case h.actions <- act:
		return true
	case <-h.done:
		return false
	}
}

func (h *Hub) handleAction(c *Client, msg ClientMessage) {
	switch strings.TrimSpace(msg.Type) {
	case TypeJoin:
		h.handleJoin(c, msg.Room)
	case TypeLeave:
		h.handleLeave(c, msg.Room)
	case TypeMessage:
		h.handleChatMessage(c, msg)
	default:
		h.sendError(c, ErrCodeUnknownType, "unknown message type")
	}
}

func (h *Hub) handleJoin(c *Client, rawRoom string) {
	room := strings.TrimSpace(rawRoom)
	if !validRoom(room) {
		h.sendError(c, ErrCodeInvalidRoom, "invalid room name")
		return
	}
	if c.room == room {
		h.sendJSON(c, ServerMessage{Type: TypeJoined, Room: room})
		return
	}

	if c.room != "" {
		oldRoom := c.room
		h.leaveRoom(c)
		h.sendJSON(c, ServerMessage{Type: TypeLeft, Room: oldRoom})
		if _, ok := h.clients[c]; !ok {
			return
		}
	}

	if h.rooms[room] == nil {
		h.rooms[room] = make(map[*Client]struct{})
	}
	h.rooms[room][c] = struct{}{}
	c.room = room
	h.sendJSON(c, ServerMessage{Type: TypeJoined, Room: room})
}

func (h *Hub) handleLeave(c *Client, rawRoom string) {
	room := strings.TrimSpace(rawRoom)
	if c.room == "" {
		h.sendError(c, ErrCodeNotInRoom, "not in any room")
		return
	}
	if room != "" && room != c.room {
		h.sendError(c, ErrCodeNotInRoom, "not in requested room")
		return
	}

	oldRoom := c.room
	h.leaveRoom(c)
	h.sendJSON(c, ServerMessage{Type: TypeLeft, Room: oldRoom})
}

func (h *Hub) handleChatMessage(c *Client, msg ClientMessage) {
	if c.room == "" {
		h.sendError(c, ErrCodeNotInRoom, "join a room before sending messages")
		return
	}

	if reqRoom := strings.TrimSpace(msg.Room); reqRoom != "" && reqRoom != c.room {
		h.sendError(c, ErrCodeRoomMismatch, "message room does not match joined room")
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		h.sendError(c, ErrCodeInvalidMessage, "message text must not be empty")
		return
	}
	if utf8.RuneCountInString(text) > MaxTextRunes {
		h.sendError(c, ErrCodeMessageTooLong, "message text exceeds 1000 characters")
		return
	}

	payload, err := json.Marshal(ServerMessage{
		Type:      TypeMessage,
		Room:      c.room,
		Sender:    c.username,
		Text:      text,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		log.Printf("ws hub: marshal broadcast: %v", err)
		return
	}
	h.broadcast(c.room, payload)
}

func (h *Hub) leaveRoom(c *Client) {
	if c.room == "" {
		return
	}
	members := h.rooms[c.room]
	if members != nil {
		delete(members, c)
		if len(members) == 0 {
			delete(h.rooms, c.room)
		}
	}
	c.room = ""
}

func (h *Hub) removeClient(c *Client) {
	if _, ok := h.clients[c]; !ok {
		return
	}
	h.leaveRoom(c)
	delete(h.clients, c)
	close(c.send)
}

func (h *Hub) broadcast(room string, payload []byte) {
	for c := range h.rooms[room] {
		h.enqueue(c, payload)
	}
}

func (h *Hub) sendError(c *Client, code, message string) {
	h.sendJSON(c, ServerMessage{Type: TypeError, Code: code, Message: message})
}

func (h *Hub) sendJSON(c *Client, msg ServerMessage) {
	payload, err := json.Marshal(msg)
	if err != nil {
		log.Printf("ws hub: marshal message: %v", err)
		return
	}
	h.enqueue(c, payload)
}

func (h *Hub) enqueue(c *Client, payload []byte) {
	select {
	case c.send <- payload:
	default:
		log.Printf("ws hub: disconnecting slow client %q", c.username)
		h.removeClient(c)
	}
}
