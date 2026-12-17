package ws_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mangahub/internal/ws"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func newTestWSServer(t *testing.T) (*httptest.Server, context.CancelFunc) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	hub := ws.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)

	handler, err := ws.NewHandler(hub, ws.WithIdentityExtractor(func(c *gin.Context) (string, bool) {
		username := c.GetHeader("X-Test-User")
		return username, username != ""
	}))
	if err != nil {
		cancel()
		t.Fatalf("new ws handler: %v", err)
	}

	router := gin.New()
	handler.Routes(router, nil)
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		cancel()
		server.Close()
	})
	return server, cancel
}

func dialWS(t *testing.T, server *httptest.Server, user, rawQuery string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws" + rawQuery
	headers := http.Header{}
	if user != "" {
		headers.Set("X-Test-User", user)
	}
	return websocket.DefaultDialer.Dial(wsURL, headers)
}

func readServerMsg(t *testing.T, conn *websocket.Conn) ws.ServerMessage {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var msg ws.ServerMessage
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read ws message: %v", err)
	}
	return msg
}

func TestAuthAndQueryTokenRejected(t *testing.T) {
	server, _ := newTestWSServer(t)

	_, response, err := dialWS(t, server, "", "")
	if err == nil || response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without identity, got response=%v err=%v", response, err)
	}

	_, response, err = dialWS(t, server, "alice", "?token=secret")
	if err == nil || response == nil || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 with query token, got response=%v err=%v", response, err)
	}
}

func TestRoomBroadcastAndSenderCannotBeSpoofed(t *testing.T) {
	server, _ := newTestWSServer(t)

	alice, _, err := dialWS(t, server, "alice", "")
	if err != nil {
		t.Fatalf("dial alice: %v", err)
	}
	defer alice.Close()

	bob, _, err := dialWS(t, server, "bob", "")
	if err != nil {
		t.Fatalf("dial bob: %v", err)
	}
	defer bob.Close()

	carol, _, err := dialWS(t, server, "carol", "")
	if err != nil {
		t.Fatalf("dial carol: %v", err)
	}
	defer carol.Close()

	_ = alice.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "one-piece"})
	_ = bob.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "one-piece"})
	_ = carol.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "naruto"})

	if got := readServerMsg(t, alice); got.Type != ws.TypeJoined || got.Room != "one-piece" {
		t.Fatalf("alice joined: got %+v", got)
	}
	if got := readServerMsg(t, bob); got.Type != ws.TypeJoined || got.Room != "one-piece" {
		t.Fatalf("bob joined: got %+v", got)
	}
	if got := readServerMsg(t, carol); got.Type != ws.TypeJoined || got.Room != "naruto" {
		t.Fatalf("carol joined: got %+v", got)
	}

	raw := []byte(`{"type":"message","room":"one-piece","sender":"admin","text":"  hello world  "}`)
	if err := alice.WriteMessage(websocket.TextMessage, raw); err != nil {
		t.Fatalf("alice write: %v", err)
	}

	gotAlice := readServerMsg(t, alice)
	gotBob := readServerMsg(t, bob)
	for _, msg := range []ws.ServerMessage{gotAlice, gotBob} {
		if msg.Type != ws.TypeMessage || msg.Room != "one-piece" ||
			msg.Sender != "alice" || msg.Text != "hello world" || msg.Timestamp == "" {
			t.Fatalf("unexpected broadcast: %+v", msg)
		}
	}

	_ = carol.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := carol.ReadMessage(); err == nil {
		t.Fatal("carol should not receive message from another room")
	}

	_ = alice.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "naruto"})
	if got := readServerMsg(t, alice); got.Type != ws.TypeLeft || got.Room != "one-piece" {
		t.Fatalf("expected left one-piece, got %+v", got)
	}
	if got := readServerMsg(t, alice); got.Type != ws.TypeJoined || got.Room != "naruto" {
		t.Fatalf("expected joined naruto, got %+v", got)
	}
}

func TestValidationErrors(t *testing.T) {
	server, _ := newTestWSServer(t)
	conn, _, err := dialWS(t, server, "alice", "")
	if err != nil {
		t.Fatalf("dial alice: %v", err)
	}
	defer conn.Close()

	_ = conn.WriteMessage(websocket.TextMessage, []byte("{bad"))
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeInvalidJSON {
		t.Fatalf("invalid json: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: "ping"})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeUnknownType {
		t.Fatalf("unknown type: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "Bad_Room"})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeInvalidRoom {
		t.Fatalf("invalid room: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeMessage, Text: "hi"})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeNotInRoom {
		t.Fatalf("not in room: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "general"})
	_ = readServerMsg(t, conn)

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeMessage, Room: "naruto", Text: "hi"})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeRoomMismatch {
		t.Fatalf("room mismatch: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeMessage, Text: "   "})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeInvalidMessage {
		t.Fatalf("empty message: got %+v", got)
	}

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeMessage, Text: strings.Repeat("a", ws.MaxTextRunes+1)})
	if got := readServerMsg(t, conn); got.Type != ws.TypeError || got.Code != ws.ErrCodeMessageTooLong {
		t.Fatalf("too long message: got %+v", got)
	}

	oversized, err := json.Marshal(ws.ClientMessage{Type: ws.TypeMessage, Text: strings.Repeat("x", ws.MaxMessageBytes)})
	if err != nil {
		t.Fatalf("marshal oversized frame: %v", err)
	}
	_ = conn.WriteMessage(websocket.TextMessage, oversized)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("expected connection error after oversized frame")
	}
}

func TestHubShutdownClosesConnections(t *testing.T) {
	server, cancel := newTestWSServer(t)
	conn, _, err := dialWS(t, server, "alice", "")
	if err != nil {
		t.Fatalf("dial alice: %v", err)
	}
	defer conn.Close()

	_ = conn.WriteJSON(ws.ClientMessage{Type: ws.TypeJoin, Room: "general"})
	_ = readServerMsg(t, conn)
	cancel()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("expected connection to close when hub shuts down")
	}
}
