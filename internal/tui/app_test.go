package tui

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestAppUserAndConnectionState(t *testing.T) {
	server := httptest.NewServer(nil)
	defer server.Close()

	app, err := NewApp(Config{
		BackendURL: server.URL,
		TCPAddr:    "localhost:9090",
		UDPAddr:    "localhost:9091",
	})
	if err != nil {
		t.Fatal(err)
	}

	app.SetCurrentUser("alice", "jwt-token")
	if got := app.CurrentUsername(); got != "alice" {
		t.Fatalf("CurrentUsername() = %q, want alice", got)
	}
	if got := app.APIClientSnapshot().Token; got != "jwt-token" {
		t.Fatalf("API client token = %q, want stored JWT", got)
	}

	app.ConnectionStatus.SetTCP(true, "session-1")
	app.ConnectionStatus.SetUDP(true)
	got := app.ConnectionStatus.Snapshot()
	if !got.TCP || got.TCPSessionID != "session-1" || !got.UDP {
		t.Fatalf("connection snapshot = %+v", got)
	}
	if got := app.APIClientSnapshot().SessionID; got != "session-1" {
		t.Fatalf("API client session ID = %q, want session-1", got)
	}

	app.ConnectionStatus.SetTCP(false, "session-1")
	if got := app.ConnectionStatus.Snapshot(); got.TCPSessionID != "" {
		t.Fatalf("disconnected TCP session ID = %q, want empty", got.TCPSessionID)
	}
	if got := app.APIClientSnapshot().SessionID; got != "" {
		t.Fatalf("disconnected API client session ID = %q, want empty", got)
	}

	app.ClearCurrentUser()
	if app.CurrentUsername() != "" || app.APIClientSnapshot().Token != "" {
		t.Fatal("ClearCurrentUser did not clear username and token")
	}
}

func TestConnectionStatusScreenReflectsSetters(t *testing.T) {
	server := httptest.NewServer(nil)
	defer server.Close()

	app, err := NewApp(Config{
		BackendURL: server.URL,
		TCPAddr:    "localhost:9090",
		UDPAddr:    "localhost:9091",
	})
	if err != nil {
		t.Fatal(err)
	}
	app.SetCurrentUser("alice", "jwt-token")
	screen := NewStatusScreen(app)
	app.ConnectionStatus.SetTCP(true, "session-2")
	app.ConnectionStatus.SetUDP(true)

	text := screen.(*tview.TextView).GetText(false)
	for _, want := range []string{"User: alice", "TCP progress sync: up", "session-2", "UDP notifications: up"} {
		if !strings.Contains(text, want) {
			t.Errorf("status text %q does not contain %q", text, want)
		}
	}
}

func TestF9NavigatesToLoginAndEscapeIsScreenLocal(t *testing.T) {
	server := httptest.NewServer(nil)
	defer server.Close()

	app, err := NewApp(Config{
		BackendURL: server.URL,
		TCPAddr:    "localhost:9090",
		UDPAddr:    "localhost:9091",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Register(PageLogin, tview.NewBox()); err != nil {
		t.Fatal(err)
	}
	if err := app.Register(PageBrowser, tview.NewBox()); err != nil {
		t.Fatal(err)
	}
	app.Navigate(PageBrowser)

	if got := app.captureKey(tcell.NewEventKey(tcell.KeyF9, 0, tcell.ModNone)); got != nil {
		t.Fatal("F9 should be consumed by the global shortcut")
	}
	if page, _ := app.Pages.GetFrontPage(); page != string(PageLogin) {
		t.Fatalf("front page after F9 = %q, want %q", page, PageLogin)
	}

	event := tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)
	if got := app.captureKey(event); got != event {
		t.Fatal("Escape should be handled by the active screen, not globally")
	}
	if page, _ := app.Pages.GetFrontPage(); page != string(PageLogin) {
		t.Fatalf("front page after Escape = %q, want %q", page, PageLogin)
	}
}
