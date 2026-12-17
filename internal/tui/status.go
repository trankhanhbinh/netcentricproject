package tui

import (
	"fmt"
	"strings"
	"sync"

	"github.com/rivo/tview"
)

type ConnectionSnapshot struct {
	HTTP         bool
	Catalog      string
	TCP          bool
	TCPSessionID string
	UDP          bool
	WebSocket    bool
}

type ConnectionStatus struct {
	mu   sync.RWMutex
	app  *App
	data ConnectionSnapshot
}

func newConnectionStatus(app *App) *ConnectionStatus {
	return &ConnectionStatus{
		app: app,
		data: ConnectionSnapshot{
			Catalog: "unknown",
		},
	}
}

func (s *ConnectionStatus) Snapshot() ConnectionSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data
}

func (s *ConnectionStatus) SetHTTP(connected bool) {
	s.mu.Lock()
	s.data.HTTP = connected
	s.mu.Unlock()
	s.refresh()
}

func (s *ConnectionStatus) SetCatalog(state string) {
	s.mu.Lock()
	s.data.Catalog = state
	s.mu.Unlock()
	s.refresh()
}

func (s *ConnectionStatus) SetTCP(connected bool, sessionID string) {
	if !connected {
		sessionID = ""
	}
	s.mu.Lock()
	s.data.TCP = connected
	s.data.TCPSessionID = sessionID
	s.mu.Unlock()
	s.app.stateMu.Lock()
	s.app.APIClient.SessionID = sessionID
	s.app.stateMu.Unlock()
	s.refresh()
}

func (s *ConnectionStatus) SetUDP(subscribed bool) {
	s.mu.Lock()
	s.data.UDP = subscribed
	s.mu.Unlock()
	s.refresh()
}

func (s *ConnectionStatus) SetWS(connected bool) {
	s.mu.Lock()
	s.data.WebSocket = connected
	s.mu.Unlock()
	s.refresh()
}

func (s *ConnectionStatus) refresh() {
	s.app.updateLater(s.app.refreshStatus)
}

func NewStatusScreen(app *App) tview.Primitive {
	view := tview.NewTextView().SetDynamicColors(false).SetWordWrap(true)
	view.SetBorder(true).SetTitle("Connection Status")
	app.status = view
	app.refreshStatus()
	return view
}

func (a *App) refreshStatus() {
	if a.status == nil {
		return
	}
	snapshot := a.ConnectionStatus.Snapshot()
	lines := []string{
		fmt.Sprintf("User: %s", valueOr(a.CurrentUsername(), "not logged in")),
		fmt.Sprintf("HTTP: %s (%s)", state(snapshot.HTTP), a.config.BackendURL),
		fmt.Sprintf("Catalog gRPC: %s", valueOr(snapshot.Catalog, "not reported")),
		fmt.Sprintf("TCP progress sync: %s (session %s; %s)", state(snapshot.TCP), valueOr(snapshot.TCPSessionID, "none"), a.config.TCPAddr),
		fmt.Sprintf("UDP notifications: %s (%s)", state(snapshot.UDP), a.config.UDPAddr),
		fmt.Sprintf("WebSocket discussion: %s", state(snapshot.WebSocket)),
		"",
		"F1 Help  F2 Browser  F3 Details  F4 Library  F5 Update  F6 Discussion  F7 Notifications  F8 Status  F9 Login",
	}
	a.status.SetText(strings.Join(lines, "\n"))
}

func state(connected bool) string {
	if connected {
		return "up"
	}
	return "down"
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
