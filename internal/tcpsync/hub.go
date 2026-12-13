package tcpsync

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"sync"
	"time"

	"mangahub/internal/auth"
	"mangahub/internal/library"
)

// Hub accepts TCP connections, authenticates them with a JWT and keeps the
// open sessions per user, so a progress update can be pushed to the user's
// other devices.
type Hub struct {
	tokens *auth.Tokens

	AuthTimeout  time.Duration // max wait for the first (auth) line
	WriteTimeout time.Duration // max time one write may block

	mu       sync.Mutex
	sessions map[int64]map[string]*session // userID → sessionID → session
}

// Hub is the library's Notifier (checked at compile time).
var _ library.Notifier = (*Hub)(nil)

// session is one authenticated TCP connection.
type session struct {
	id     string
	userID int64
	conn   net.Conn

	// wmu serialises writes: the read goroutine (pong) and an HTTP handler
	// goroutine (progress push) may write at the same time, and their JSON
	// lines must not interleave.
	wmu sync.Mutex
}

func NewHub(tokens *auth.Tokens) *Hub {
	return &Hub{
		tokens:       tokens,
		AuthTimeout:  5 * time.Second,
		WriteTimeout: 2 * time.Second,
		sessions:     make(map[int64]map[string]*session),
	}
}

// Serve accepts connections on ln until ctx is cancelled, handling each one
// in its own goroutine. It returns nil after a normal shutdown.
func (h *Hub) Serve(ctx context.Context, ln net.Listener) error {
	go func() {
		<-ctx.Done()
		ln.Close() // unblocks Accept below
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go h.handleConn(conn)
	}
}

// handleConn runs for the whole life of one connection. Any read error or
// EOF just ends the function: the deferred calls remove the session and
// close the socket, so a client disconnect never crashes the server.
func (h *Hub) handleConn(conn net.Conn) {
	defer conn.Close()

	// TCP is a byte stream: one Read may return half a message or two
	// messages. The Scanner splits the stream on '\n', so each Scan() gives
	// exactly one JSON message.
	sc := bufio.NewScanner(conn)

	// 1. Authenticate. The deadline stops a client that connects and never
	//    sends anything from holding a goroutine forever.
	conn.SetReadDeadline(time.Now().Add(h.AuthTimeout))
	if !sc.Scan() {
		return // timeout, EOF or read error
	}
	var first Message
	if err := json.Unmarshal(sc.Bytes(), &first); err != nil || first.Type != TypeAuth {
		h.reject(conn, "first message must be auth")
		return
	}
	id, err := h.tokens.Parse(first.Token)
	if err != nil {
		h.reject(conn, "invalid or expired token")
		return
	}

	// 2. Register the session.
	s := &session{id: newSessionID(), userID: id.UserID, conn: conn}
	h.add(s)
	defer h.remove(s)
	log.Printf("tcp: %s connected as %s (session %s)", conn.RemoteAddr(), id.Username, s.id)

	if err := s.send(Message{Type: TypeAuthOK, SessionID: s.id}, h.WriteTimeout); err != nil {
		return
	}
	conn.SetReadDeadline(time.Time{}) // no deadline after auth: idle clients may stay

	// 3. Read loop until the client goes away.
	for sc.Scan() {
		var m Message
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			s.send(Message{Type: TypeError, Error: "invalid JSON"}, h.WriteTimeout)
			continue
		}
		switch m.Type {
		case TypePing:
			s.send(Message{Type: TypePong}, h.WriteTimeout)
		default:
			s.send(Message{Type: TypeError, Error: "unknown message type"}, h.WriteTimeout)
		}
	}
	log.Printf("tcp: session %s closed", s.id)
}

// reject sends auth_error to a not-yet-authenticated connection.
// The caller closes the connection afterwards.
func (h *Hub) reject(conn net.Conn, reason string) {
	conn.SetWriteDeadline(time.Now().Add(h.WriteTimeout))
	writeLine(conn, Message{Type: TypeAuthError, Error: reason})
}

// PublishProgress pushes a progress_updated event to every session of
// userID except exceptSession. It is called by the library HTTP handler
// after the database update succeeded.
func (h *Hub) PublishProgress(userID int64, exceptSession string, e library.Entry) {
	chapter := e.CurrentChapter
	msg := Message{
		Type:    TypeProgressUpdated,
		MangaID: e.MangaID,
		Chapter: &chapter,
		Status:  e.Status,
		Version: e.Version,
	}

	// Copy the targets under the lock, then write without it: network I/O
	// can be slow, and holding the mutex would block every connect,
	// disconnect and other publish meanwhile.
	h.mu.Lock()
	var targets []*session
	for sid, s := range h.sessions[userID] {
		if sid != exceptSession {
			targets = append(targets, s)
		}
	}
	h.mu.Unlock()

	for _, s := range targets {
		if err := s.send(msg, h.WriteTimeout); err != nil {
			// Dead or stuck client: close it. Its read loop then fails and
			// removes the session. Other targets still get the event.
			log.Printf("tcp: push to session %s failed: %v", s.id, err)
			s.conn.Close()
		}
	}
}

// Sessions returns how many sessions userID has open (for tests and the
// status screen).
func (h *Hub) Sessions(userID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.sessions[userID])
}

func (h *Hub) add(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sessions[s.userID] == nil {
		h.sessions[s.userID] = make(map[string]*session)
	}
	h.sessions[s.userID][s.id] = s
}

func (h *Hub) remove(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sessions[s.userID], s.id)
	if len(h.sessions[s.userID]) == 0 {
		delete(h.sessions, s.userID)
	}
}

// send writes one message with a write deadline, so a client that stopped
// reading cannot block the caller for longer than timeout.
func (s *session) send(m Message, timeout time.Duration) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.conn.SetWriteDeadline(time.Now().Add(timeout))
	return writeLine(s.conn, m)
}

// writeLine encodes m as JSON plus '\n' and writes it in a single Write.
func writeLine(conn net.Conn, m Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = conn.Write(append(b, '\n'))
	return err
}

// newSessionID returns 16 random hex characters.
func newSessionID() string {
	b := make([]byte, 8)
	rand.Read(b) // never returns an error (Go 1.24+)
	return hex.EncodeToString(b)
}
