package wsclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"mangahub/internal/wsclient"

	"github.com/gorilla/websocket"
)

func TestDialValidation(t *testing.T) {
	ctx := context.Background()
	if _, err := wsclient.Dial(ctx, "http://localhost:8080/ws", "tok"); err == nil {
		t.Fatal("expected error for non-ws scheme")
	}
	if _, err := wsclient.Dial(ctx, "ws://localhost:8080/ws", ""); err == nil {
		t.Fatal("expected error for empty token")
	}
}

func TestClientHeaderAuthAndLifecycle(t *testing.T) {
	var (
		gotAuth  string
		gotQuery string
		mu       sync.Mutex
	)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotQuery = r.URL.RawQuery
		mu.Unlock()

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		for {
			var req struct {
				Type string `json:"type"`
				Room string `json:"room"`
				Text string `json:"text"`
			}
			if err := conn.ReadJSON(&req); err != nil {
				return
			}
			switch req.Type {
			case "join":
				_ = conn.WriteJSON(wsclient.Event{Type: "joined", Room: req.Room})
			case "leave":
				_ = conn.WriteJSON(wsclient.Event{Type: "left", Room: req.Room})
			case "message":
				_ = conn.WriteJSON(wsclient.Event{Type: "message", Room: req.Room, Sender: "alice", Text: req.Text})
			}
		}
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client, err := wsclient.Dial(ctx, wsURL, "jwt-123")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()

	mu.Lock()
	if gotAuth != "Bearer jwt-123" || gotQuery != "" {
		mu.Unlock()
		t.Fatalf("auth=%q query=%q, want Bearer jwt-123 and empty query", gotAuth, gotQuery)
	}
	mu.Unlock()

	events := make(chan wsclient.Event, 4)
	states := make(chan bool, 4)
	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Run(ctx,
			func(event wsclient.Event) { events <- event },
			func(connected bool) { states <- connected },
		)
	}()

	if connected := <-states; !connected || !client.IsConnected() {
		t.Fatalf("expected connected state true, got %v", connected)
	}

	if err := client.Join("general"); err != nil {
		t.Fatalf("join: %v", err)
	}
	if event := <-events; event.Type != "joined" || client.CurrentRoom() != "general" {
		t.Fatalf("unexpected join event/state: %+v room=%q", event, client.CurrentRoom())
	}

	if err := client.SendMessage("general", "hello"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if event := <-events; event.Type != "message" || event.Text != "hello" {
		t.Fatalf("unexpected message event: %+v", event)
	}

	if err := client.Leave("general"); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if event := <-events; event.Type != "left" || client.CurrentRoom() != "" {
		t.Fatalf("unexpected leave event/state: %+v room=%q", event, client.CurrentRoom())
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run after cancel returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit on cancel")
	}

	if connected := <-states; connected || client.IsConnected() {
		t.Fatalf("expected disconnected state false, got %v", connected)
	}
}
