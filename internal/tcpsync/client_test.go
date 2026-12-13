package tcpsync

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"mangahub/internal/auth"
	"mangahub/internal/library"
)

func TestClientReceivesProgress(t *testing.T) {
	hub, tokens, addr := startHub(t)
	tok, _ := tokens.Issue(auth.Identity{UserID: 1, Username: "alice"})

	c, err := Dial(context.Background(), addr, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.SessionID == "" {
		t.Fatal("empty session id")
	}

	events := make(chan Message, 1)
	runErr := make(chan error, 1)
	go func() { runErr <- c.Run(func(m Message) { events <- m }) }()

	hub.PublishProgress(1, "", library.Entry{MangaID: "one-piece", CurrentChapter: 25, Version: 2})

	select {
	case m := <-events:
		if m.MangaID != "one-piece" || m.Chapter == nil || *m.Chapter != 25 || m.Version != 2 {
			t.Fatalf("event = %+v", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event received")
	}

	// Close must make Run return.
	c.Close()
	select {
	case err := <-runErr:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Run after Close returned %v, want net.ErrClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after Close")
	}
}

func TestClientSkipsOwnSession(t *testing.T) {
	hub, tokens, addr := startHub(t)
	tok, _ := tokens.Issue(auth.Identity{UserID: 1, Username: "alice"})

	c, err := Dial(context.Background(), addr, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	events := make(chan Message, 1)
	go c.Run(func(m Message) { events <- m })

	hub.PublishProgress(1, c.SessionID, library.Entry{MangaID: "one-piece", Version: 2})
	select {
	case m := <-events:
		t.Fatalf("own session received %+v", m)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestClientBadToken(t *testing.T) {
	_, _, addr := startHub(t)
	_, err := Dial(context.Background(), addr, "not-a-jwt")
	if !errors.Is(err, ErrAuthRejected) {
		t.Fatalf("err = %v, want ErrAuthRejected", err)
	}
}

func TestClientServerDown(t *testing.T) {
	// Grab a free port, then close it so nothing listens there.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()

	if _, err := Dial(context.Background(), addr, "x"); err == nil {
		t.Fatal("Dial to closed port succeeded")
	}
}
