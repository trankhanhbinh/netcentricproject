package ws

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"mangahub/internal/auth"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 54 * time.Second
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

type IdentityExtractor func(c *gin.Context) (string, bool)

type Option func(*Handler)

func WithIdentityExtractor(fn IdentityExtractor) Option {
	return func(h *Handler) {
		h.identity = fn
	}
}

// Handler upgrades authenticated HTTP requests to WebSocket connections.
type Handler struct {
	hub      *Hub
	identity IdentityExtractor
}

func NewHandler(hub *Hub, opts ...Option) (*Handler, error) {
	if hub == nil {
		return nil, errors.New("websocket hub is required")
	}

	h := &Handler{hub: hub, identity: defaultIdentityExtractor}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	if h.identity == nil {
		return nil, errors.New("identity extractor is required")
	}
	return h, nil
}

// Routes registers GET /ws, applying authMW before the upgrade when provided.
func (h *Handler) Routes(r gin.IRoutes, authMW gin.HandlerFunc) {
	if authMW != nil {
		r.GET("/ws", authMW, h.ServeWS)
		return
	}
	r.GET("/ws", h.ServeWS)
}

func (h *Handler) ServeWS(c *gin.Context) {
	if _, hasQueryToken := c.GetQuery("token"); hasQueryToken {
		c.JSON(http.StatusBadRequest, gin.H{"error": "jwt must be sent in Authorization header"})
		return
	}

	username, ok := h.identity(c)
	if !ok || username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ws upgrade failed for %q: %v", username, err)
		return
	}

	client := &Client{
		hub:      h.hub,
		conn:     conn,
		username: username,
		send:     make(chan []byte, SendBufferSize),
	}
	if !h.hub.Register(client) {
		client.closeConn()
		return
	}

	go h.writePump(client)
	go h.readPump(client)
}

func (h *Handler) readPump(c *Client) {
	defer func() {
		h.hub.Unregister(c)
		c.closeConn()
	}()

	c.conn.SetReadLimit(MaxMessageBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway,
				websocket.CloseNormalClosure,
				websocket.CloseNoStatusReceived,
			) {
				log.Printf("ws read error for %q: %v", c.username, err)
			}
			return
		}

		var msg ClientMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			if !h.hub.submit(action{client: c, kind: actionInvalidJSON}) {
				return
			}
			continue
		}
		if !h.hub.submit(action{client: c, kind: actionMessage, msg: msg}) {
			return
		}
	}
}

func (h *Handler) writePump(c *Client) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.closeConn()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
				)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func defaultIdentityExtractor(c *gin.Context) (string, bool) {
	identity := auth.CurrentUser(c)
	if identity.Username == "" {
		return "", false
	}
	return identity.Username, true
}
