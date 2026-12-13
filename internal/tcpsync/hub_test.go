package tcpsync

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"mangahub/internal/auth"
	"mangahub/internal/library"
)

// startHub runs a hub on a random local port and returns it with its address.
func startHub(t *testing.T) (*Hub, *auth.Tokens, string) {
	t.Helper()
	tokens := auth.NewTokens("test-secret", time.Hour)
	hub := NewHub(tokens)
	hub.AuthTimeout = 200 * time.Millisecond

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- hub.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve returned %v", err)
		}
	})
	return hub, tokens, ln.Addr().String()
}

// testClient is a raw TCP client that speaks newline-delimited JSON.
type testClient struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, addr string) *testClient {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &testClient{t: t, conn: conn, r: bufio.NewReader(conn)}
}

func (c *testClient) writeRaw(s string) {
	c.t.Helper()
	if _, err := c.conn.Write([]byte(s)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *testClient) send(m Message) {
	c.t.Helper()
	b, _ := json.Marshal(m)
	c.writeRaw(string(b) + "\n")
}

// read returns the next message, failing the test after 2 s.
func (c *testClient) read() Message {
	c.t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		c.t.Fatalf("read: %v", err)
	}
	var m Message
	if err := json.Unmarshal(line, &m); err != nil {
		c.t.Fatalf("decode %q: %v", line, err)
	}
	return m
}

// expectClosed checks that the server closed the connection.
func (c *testClient) expectClosed() {
	c.t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.r.ReadByte(); !errors.Is(err, io.EOF) {
		c.t.Fatalf("expected EOF, got %v", err)
	}
}

// login dials and authenticates as userID, returning the client and its session id.
func login(t *testing.T, tokens *auth.Tokens, addr string, userID int64) (*testClient, string) {
	t.Helper()
	tok, err := tokens.Issue(auth.Identity{UserID: userID, Username: "u"})
	if err != nil {
		t.Fatal(err)
	}
	c := dial(t, addr)
	c.send(Message{Type: TypeAuth, Token: tok})
	m := c.read()
	if m.Type != TypeAuthOK || m.SessionID == "" {
		t.Fatalf("auth reply = %+v, want auth_ok with session_id", m)
	}
	return c, m.SessionID
}

// waitFor polls cond for up to 2 s (session removal happens asynchronously).
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestAuthOK(t *testing.T) {
	hub, tokens, addr := startHub(t)
	login(t, tokens, addr, 1)
	if n := hub.Sessions(1); n != 1 {
		t.Fatalf("sessions = %d, want 1", n)
	}
}

func TestAuthRejected(t *testing.T) {
	_, _, addr := startHub(t)
	for name, line := range map[string]string{
		"bad token":      `{"type":"auth","token":"not-a-jwt"}` + "\n",
		"not auth first": `{"type":"ping"}` + "\n",
		"not JSON":       "hello\n",
	} {
		t.Run(name, func(t *testing.T) {
			c := dial(t, addr)
			c.writeRaw(line)
			if m := c.read(); m.Type != TypeAuthError {
				t.Fatalf("got %+v, want auth_error", m)
			}
			c.expectClosed()
		})
	}
}

func TestAuthTimeout(t *testing.T) {
	_, _, addr := startHub(t)
	c := dial(t, addr) // sends nothing
	c.expectClosed()
}

func TestPing(t *testing.T) {
	_, tokens, addr := startHub(t)
	c, _ := login(t, tokens, addr, 1)
	c.send(Message{Type: TypePing})
	if m := c.read(); m.Type != TypePong {
		t.Fatalf("got %+v, want pong", m)
	}
}

// Two messages in one TCP write must still be read as two messages.
func TestTwoMessagesInOneWrite(t *testing.T) {
	_, tokens, addr := startHub(t)
	tok, _ := tokens.Issue(auth.Identity{UserID: 1, Username: "u"})
	c := dial(t, addr)

	authLine, _ := json.Marshal(Message{Type: TypeAuth, Token: tok})
	c.writeRaw(string(authLine) + "\n" + `{"type":"ping"}` + "\n")

	if m := c.read(); m.Type != TypeAuthOK {
		t.Fatalf("first reply = %+v, want auth_ok", m)
	}
	if m := c.read(); m.Type != TypePong {
		t.Fatalf("second reply = %+v, want pong", m)
	}
}

func TestPublishOnlyToOtherSessionsOfSameUser(t *testing.T) {
	hub, tokens, addr := startHub(t)
	const alice, bob = 1, 2
	a1, a1ID := login(t, tokens, addr, alice)
	a2, _ := login(t, tokens, addr, alice)
	b1, _ := login(t, tokens, addr, bob)

	hub.PublishProgress(alice, a1ID, library.Entry{
		MangaID: "one-piece", CurrentChapter: 25, Status: "reading", Version: 2,
	})

	m := a2.read()
	if m.Type != TypeProgressUpdated || m.MangaID != "one-piece" ||
		m.Chapter == nil || *m.Chapter != 25 || m.Version != 2 {
		t.Fatalf("a2 got %+v, want progress_updated one-piece ch 25 v2", m)
	}

	// PublishProgress has returned, so any event for a1 or b1 is already
	// written. If they now send ping, the very next line must be pong.
	for name, c := range map[string]*testClient{"sender a1": a1, "other user b1": b1} {
		c.send(Message{Type: TypePing})
		if m := c.read(); m.Type != TypePong {
			t.Fatalf("%s got %+v, want only pong", name, m)
		}
	}
}

func TestChapterZeroIsSent(t *testing.T) {
	hub, tokens, addr := startHub(t)
	c, _ := login(t, tokens, addr, 1)
	hub.PublishProgress(1, "", library.Entry{MangaID: "one-piece", CurrentChapter: 0, Version: 3})
	if m := c.read(); m.Chapter == nil || *m.Chapter != 0 {
		t.Fatalf("got %+v, want chapter 0 present", m)
	}
}

func TestDisconnectRemovesSession(t *testing.T) {
	hub, tokens, addr := startHub(t)
	c, _ := login(t, tokens, addr, 1)
	c.conn.Close()

	waitFor(t, "session removed", func() bool { return hub.Sessions(1) == 0 })

	// Publishing to a user with no sessions must be a no-op, not a crash.
	hub.PublishProgress(1, "", library.Entry{MangaID: "one-piece", Version: 2})
}
