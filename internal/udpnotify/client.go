package udpnotify

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

// Client is the TUI side. It owns ONE UDP socket and uses it both to send
// subscribe and to receive alerts. That matters: the server replies to the
// source address of the subscribe datagram, so a second socket (another
// local port) would never get the alerts.
type Client struct {
	conn  *net.UDPConn
	token string
}

// Dial creates the socket. DialUDP picks a free local port and "connects"
// the socket to the server: nothing is sent yet, but the OS now drops
// datagrams from any other address, and Write needs no destination.
func Dial(addr, token string) (*Client, error) {
	raddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, token: token}, nil
}

// LocalAddr is the address the server will record for this client.
func (c *Client) LocalAddr() string { return c.conn.LocalAddr().String() }

// Subscribe sends one subscribe datagram. The ack arrives through Run.
func (c *Client) Subscribe() error { return c.write(TypeSubscribe) }

// Unsubscribe sends one unsubscribe datagram.
func (c *Client) Unsubscribe() error { return c.write(TypeUnsubscribe) }

// KeepSubscribed re-sends subscribe every interval until ctx is done. This
// covers a lost subscribe datagram, the server's TTL, and a server restart
// (which forgets all addresses).
func (c *Client) KeepSubscribed(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.Subscribe() // best effort; an error here is retried next tick
		}
	}
}

// Run reads datagrams and calls onMessage for each valid one (acks, errors
// and new_chapter). It blocks until Close, then returns nil.
//
// The TUI must wrap widget changes made in onMessage in app.QueueUpdateDraw,
// because onMessage runs on this network goroutine.
func (c *Client) Run(onMessage func(Message)) error {
	buf := make([]byte, maxDatagram)
	for {
		n, err := c.conn.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			// e.g. the server is down and the OS reported "port
			// unreachable". Keep reading: KeepSubscribed will register
			// again once the server is back.
			time.Sleep(200 * time.Millisecond)
			continue
		}
		var m Message
		if json.Unmarshal(buf[:n], &m) != nil {
			continue
		}
		onMessage(m)
	}
}

// Close closes the socket; Run then returns. Call Unsubscribe first for a
// clean logout (it is fine if that datagram is lost: the TTL cleans up).
func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) write(typ string) error {
	data, err := json.Marshal(Message{Type: typ, Token: c.token})
	if err != nil {
		return err
	}
	_, err = c.conn.Write(data)
	return err
}
