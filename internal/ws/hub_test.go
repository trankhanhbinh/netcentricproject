package ws

import "testing"

func TestEnqueueDisconnectsSlowClient(t *testing.T) {
	hub := NewHub()
	client := &Client{
		username: "slow",
		room:     "general",
		send:     make(chan []byte, 1),
	}
	hub.clients[client] = struct{}{}
	hub.rooms["general"] = map[*Client]struct{}{client: {}}

	hub.enqueue(client, []byte("first"))
	hub.enqueue(client, []byte("overflow"))

	if _, ok := hub.clients[client]; ok {
		t.Fatal("expected slow client to be removed")
	}
	if _, ok := hub.rooms["general"][client]; ok {
		t.Fatal("expected slow client to leave its room")
	}
	if got := <-client.send; string(got) != "first" {
		t.Fatalf("expected buffered frame to remain, got %q", got)
	}
	if _, ok := <-client.send; ok {
		t.Fatal("expected slow client's send channel to be closed")
	}
}
