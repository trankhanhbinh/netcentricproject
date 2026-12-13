package tcpsync

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// ErrAuthRejected means the server answered auth_error (bad or expired token).
var ErrAuthRejected = errors.New("tcp auth rejected")

// dialTimeout bounds connect + auth when ctx has no deadline of its own.
const dialTimeout = 5 * time.Second

// Client is the TUI side of the progress-sync connection.
type Client struct {
	conn      net.Conn
	sc        *bufio.Scanner
	SessionID string // from auth_ok; send it as X-Session-ID with progress PUTs
}

// Dial connects to addr, sends the auth line and waits for auth_ok.
func Dial(ctx context.Context, addr, token string) (*Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}

	// The whole handshake must finish before the deadline, so a server that
	// accepts but never answers cannot hang the TUI.
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(dialTimeout)
	}
	conn.SetDeadline(deadline)

	if err := writeLine(conn, Message{Type: TypeAuth, Token: token}); err != nil {
		conn.Close()
		return nil, err
	}

	sc := bufio.NewScanner(conn)
	if !sc.Scan() {
		conn.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
		return nil, io.ErrUnexpectedEOF
	}
	var reply Message
	if err := json.Unmarshal(sc.Bytes(), &reply); err != nil {
		conn.Close()
		return nil, fmt.Errorf("bad auth reply: %w", err)
	}
	switch reply.Type {
	case TypeAuthOK:
	case TypeAuthError:
		conn.Close()
		return nil, fmt.Errorf("%w: %s", ErrAuthRejected, reply.Error)
	default:
		conn.Close()
		return nil, fmt.Errorf("unexpected auth reply %q", reply.Type)
	}

	conn.SetDeadline(time.Time{}) // connected: wait for pushes as long as needed
	return &Client{conn: conn, sc: sc, SessionID: reply.SessionID}, nil
}

// Run reads pushes until the connection ends and calls onProgress for every
// progress_updated event. It runs on its own goroutine, so onProgress must
// not touch tview widgets directly: wrap changes in app.QueueUpdateDraw.
//
// Run returns the read error, io.EOF if the server closed the connection,
// or net.ErrClosed after Close.
func (c *Client) Run(onProgress func(Message)) error {
	for c.sc.Scan() {
		var m Message
		if err := json.Unmarshal(c.sc.Bytes(), &m); err != nil {
			continue // ignore a malformed line rather than drop the connection
		}
		if m.Type == TypeProgressUpdated {
			onProgress(m)
		}
	}
	if err := c.sc.Err(); err != nil {
		return err
	}
	return io.EOF
}

// Close ends the connection; a running Run then returns.
func (c *Client) Close() error { return c.conn.Close() }
