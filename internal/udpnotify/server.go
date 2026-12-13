package udpnotify

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"sync"
	"time"

	"mangahub/internal/auth"
)

// Server receives subscribe/unsubscribe datagrams and broadcasts
// new_chapter datagrams to the recorded return addresses.
//
// UDP has no connection: the only thing that identifies a subscriber is
// the source address (IP:port) of its subscribe datagram. The server
// stores it and later sends to it with WriteToUDP. Delivery is best
// effort: a datagram can be lost and nobody is told.
type Server struct {
	tokens *auth.Tokens
	conn   *net.UDPConn

	// TTL drops a subscriber that has not re-sent subscribe for this long,
	// so addresses of clients that vanished without unsubscribing expire.
	TTL time.Duration

	mu   sync.Mutex
	subs map[string]*subscriber // key: addr.String(), e.g. "127.0.0.1:51234"
}

type subscriber struct {
	addr     *net.UDPAddr
	userID   int64
	lastSeen time.Time
}

// NewServer uses conn (from net.ListenUDP) for both receiving and sending,
// so alerts come from the same port clients subscribed to.
func NewServer(tokens *auth.Tokens, conn *net.UDPConn) *Server {
	return &Server{
		tokens: tokens,
		conn:   conn,
		TTL:    10 * time.Minute,
		subs:   make(map[string]*subscriber),
	}
}

// Serve reads datagrams until ctx is cancelled, then closes the socket and
// returns nil.
func (s *Server) Serve(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		s.conn.Close() // unblocks ReadFromUDP below
	}()

	buf := make([]byte, maxDatagram)
	for {
		n, addr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			// Not fatal. On Windows, after we send to a port where nobody
			// listens, the ICMP "port unreachable" reply surfaces here as
			// a read error (WSAECONNRESET). Stopping the loop would let one
			// dead receiver take the whole notifier down.
			log.Printf("udp: read: %v", err)
			continue
		}
		s.handle(buf[:n], addr)
	}
}

func (s *Server) handle(data []byte, addr *net.UDPAddr) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		s.send(addr, Message{Type: TypeError, Error: "invalid JSON"})
		return
	}
	if m.Type != TypeSubscribe && m.Type != TypeUnsubscribe {
		s.send(addr, Message{Type: TypeError, Error: "unknown type"})
		return
	}

	id, err := s.tokens.Parse(m.Token)
	if err != nil {
		s.send(addr, Message{Type: TypeError, Error: "invalid or expired token"})
		return
	}

	key := addr.String()
	s.mu.Lock()
	if m.Type == TypeSubscribe {
		// Re-subscribing from the same address just refreshes lastSeen.
		s.subs[key] = &subscriber{addr: addr, userID: id.UserID, lastSeen: time.Now()}
	} else if sub, ok := s.subs[key]; ok && sub.userID == id.UserID {
		// Only the user who subscribed this address may unsubscribe it.
		delete(s.subs, key)
	}
	s.mu.Unlock()

	if m.Type == TypeSubscribe {
		log.Printf("udp: %s subscribed from %s", id.Username, key)
		s.send(addr, Message{Type: TypeSubscribed})
	} else {
		log.Printf("udp: %s unsubscribed %s", id.Username, key)
		s.send(addr, Message{Type: TypeUnsubscribed})
	}
}

// NotifyNewChapter broadcasts a new_chapter datagram to every live
// subscriber. It returns how many datagrams were SENT; UDP cannot tell us
// how many arrived.
func (s *Server) NotifyNewChapter(mangaID, title string, chapter int) int {
	data, err := json.Marshal(Message{Type: TypeNewChapter, MangaID: mangaID, Title: title, Chapter: chapter})
	if err != nil {
		log.Printf("udp: marshal: %v", err)
		return 0
	}

	// Copy the addresses under the lock, send without it, so a slow send
	// never blocks a subscribe being handled at the same time.
	var targets []*net.UDPAddr
	now := time.Now()
	s.mu.Lock()
	for key, sub := range s.subs {
		if now.Sub(sub.lastSeen) > s.TTL {
			delete(s.subs, key)
			continue
		}
		targets = append(targets, sub.addr)
	}
	s.mu.Unlock()

	sent := 0
	for _, addr := range targets {
		if _, err := s.conn.WriteToUDP(data, addr); err != nil {
			log.Printf("udp: send to %s: %v", addr, err) // skip it, keep going
			continue
		}
		sent++
	}
	log.Printf("udp: new_chapter %s ch.%d sent to %d subscriber(s)", mangaID, chapter, sent)
	return sent
}

// Subscribers returns the number of stored addresses (expired ones included
// until the next broadcast prunes them).
func (s *Server) Subscribers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

func (s *Server) send(addr *net.UDPAddr, m Message) {
	data, _ := json.Marshal(m)
	if _, err := s.conn.WriteToUDP(data, addr); err != nil {
		log.Printf("udp: reply to %s: %v", addr, err)
	}
}
