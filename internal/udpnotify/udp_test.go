package udpnotify

import (
	"context"
	"net"
	"testing"
	"time"

	"mangahub/internal/auth"
)

const wait = 2 * time.Second

// startServer runs a real UDP server on a free localhost port.
func startServer(t *testing.T) (*Server, string, *auth.Tokens) {
	t.Helper()
	tokens := auth.NewTokens("test-secret", time.Hour)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(tokens, conn)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { srv.Serve(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return srv, conn.LocalAddr().String(), tokens
}

// testClient is a Client whose received messages go to a channel.
type testClient struct {
	*Client
	msgs chan Message
}

func newClient(t *testing.T, addr string, tokens *auth.Tokens, userID int64) *testClient {
	t.Helper()
	token, _ := tokens.Issue(auth.Identity{UserID: userID, Username: "user"})
	c, err := Dial(addr, token)
	if err != nil {
		t.Fatal(err)
	}
	tc := &testClient{Client: c, msgs: make(chan Message, 16)}
	go c.Run(func(m Message) { tc.msgs <- m })
	t.Cleanup(func() { c.Close() })
	return tc
}

// expect waits for the next message and checks its type.
func (tc *testClient) expect(t *testing.T, typ string) Message {
	t.Helper()
	select {
	case m := <-tc.msgs:
		if m.Type != typ {
			t.Fatalf("got %+v, want type %q", m, typ)
		}
		return m
	case <-time.After(wait):
		t.Fatalf("timed out waiting for %q", typ)
	}
	return Message{}
}

// expectNothing checks that no message arrives within a short window.
func (tc *testClient) expectNothing(t *testing.T) {
	t.Helper()
	select {
	case m := <-tc.msgs:
		t.Fatalf("unexpected message %+v", m)
	case <-time.After(300 * time.Millisecond):
	}
}

func (tc *testClient) subscribe(t *testing.T) {
	t.Helper()
	if err := tc.Subscribe(); err != nil {
		t.Fatal(err)
	}
	tc.expect(t, TypeSubscribed)
}

func TestTwoSubscribersReceiveUnsubscribedDoesNot(t *testing.T) {
	srv, addr, tokens := startServer(t)
	a := newClient(t, addr, tokens, 1)
	b := newClient(t, addr, tokens, 2)
	c := newClient(t, addr, tokens, 3) // never subscribes

	a.subscribe(t)
	b.subscribe(t)

	if sent := srv.NotifyNewChapter("one-piece", "One Piece", 1101); sent != 2 {
		t.Fatalf("sent = %d, want 2", sent)
	}
	for _, tc := range []*testClient{a, b} {
		m := tc.expect(t, TypeNewChapter)
		if m.MangaID != "one-piece" || m.Chapter != 1101 || m.Title != "One Piece" {
			t.Fatalf("got %+v", m)
		}
	}
	c.expectNothing(t)
}

func TestUnsubscribeStopsAlerts(t *testing.T) {
	srv, addr, tokens := startServer(t)
	a := newClient(t, addr, tokens, 1)
	a.subscribe(t)

	a.Unsubscribe()
	a.expect(t, TypeUnsubscribed)

	if sent := srv.NotifyNewChapter("naruto", "Naruto", 701); sent != 0 {
		t.Fatalf("sent = %d, want 0", sent)
	}
	a.expectNothing(t)
}

func TestResubscribeDoesNotDuplicate(t *testing.T) {
	srv, addr, tokens := startServer(t)
	a := newClient(t, addr, tokens, 1)
	a.subscribe(t)
	a.subscribe(t) // same socket = same address = same entry

	if n := srv.Subscribers(); n != 1 {
		t.Fatalf("subscribers = %d, want 1", n)
	}
}

func TestRejectsBadInput(t *testing.T) {
	srv, addr, tokens := startServer(t)

	bad, err := Dial(addr, "not-a-jwt")
	if err != nil {
		t.Fatal(err)
	}
	tc := &testClient{Client: bad, msgs: make(chan Message, 4)}
	go bad.Run(func(m Message) { tc.msgs <- m })
	defer bad.Close()

	bad.Subscribe()
	if m := tc.expect(t, TypeError); m.Error == "" {
		t.Fatal("error message is empty")
	}

	bad.conn.Write([]byte("{not json"))
	tc.expect(t, TypeError)

	if n := srv.Subscribers(); n != 0 {
		t.Fatalf("subscribers = %d, want 0", n)
	}

	// The server is still serving valid clients afterwards.
	newClient(t, addr, tokens, 1).subscribe(t)
}

// A subscriber that disappears without unsubscribing must not break the
// server. On Windows the send to the dead port makes the next ReadFromUDP
// fail with WSAECONNRESET; the server has to keep going.
func TestDeadSubscriberDoesNotBreakServer(t *testing.T) {
	srv, addr, tokens := startServer(t)

	dead := newClient(t, addr, tokens, 1)
	dead.subscribe(t)
	dead.Close() // port now closed, server still has the address

	srv.NotifyNewChapter("naruto", "Naruto", 701) // goes to a closed port
	time.Sleep(100 * time.Millisecond)            // let any ICMP error arrive

	alive := newClient(t, addr, tokens, 2)
	alive.subscribe(t) // server read loop is still running
	srv.NotifyNewChapter("naruto", "Naruto", 702)
	if m := alive.expect(t, TypeNewChapter); m.Chapter != 702 {
		t.Fatalf("got %+v", m)
	}
}

func TestExpiredSubscriberIsDropped(t *testing.T) {
	srv, addr, tokens := startServer(t)
	srv.TTL = 50 * time.Millisecond

	a := newClient(t, addr, tokens, 1)
	a.subscribe(t)
	time.Sleep(100 * time.Millisecond)

	if sent := srv.NotifyNewChapter("naruto", "Naruto", 701); sent != 0 {
		t.Fatalf("sent = %d, want 0 after TTL", sent)
	}
	if n := srv.Subscribers(); n != 0 {
		t.Fatalf("subscribers = %d, want 0", n)
	}
}

func TestOnlyOwnerCanUnsubscribe(t *testing.T) {
	srv, addr, tokens := startServer(t)
	a := newClient(t, addr, tokens, 1)
	a.subscribe(t)

	// Same socket (same address) but a different user's token.
	other, _ := tokens.Issue(auth.Identity{UserID: 99, Username: "mallory"})
	a.token = other
	a.Unsubscribe()
	a.expect(t, TypeUnsubscribed)

	if n := srv.Subscribers(); n != 1 {
		t.Fatalf("subscribers = %d, want 1 (not removed by another user)", n)
	}
}
