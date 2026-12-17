package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mangahub/internal/tcpsync"
	"mangahub/internal/tui"
)

func TestUserConnectionsStartAndStop(t *testing.T) {
	tcpAddr := startNetworkTestTCP(t)
	udpAddr := startNetworkTestUDP(t)
	backend := httptest.NewServer(http.NotFoundHandler())
	defer backend.Close()

	app, err := tui.NewApp(tui.Config{
		BackendURL: backend.URL,
		TCPAddr:    tcpAddr,
		UDPAddr:    udpAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	library := tui.NewLibraryScreen(app, nil)
	notifications := tui.NewNotificationsScreen(app)
	connections := newUserConnections(app, library, notifications)

	connections.start("test-token")
	waitForConnectionState(t, app, true)
	snapshot := app.ConnectionStatus.Snapshot()
	if snapshot.TCPSessionID != "session-test" {
		t.Fatalf("TCP session ID = %q, want session-test", snapshot.TCPSessionID)
	}

	connections.stop()
	snapshot = app.ConnectionStatus.Snapshot()
	if snapshot.TCP || snapshot.TCPSessionID != "" || snapshot.UDP {
		t.Fatalf("connection state after stop = %+v", snapshot)
	}
}

func startNetworkTestTCP(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		scanner := bufio.NewScanner(conn)
		if !scanner.Scan() {
			return
		}
		var message tcpsync.Message
		if json.Unmarshal(scanner.Bytes(), &message) != nil || message.Type != tcpsync.TypeAuth {
			return
		}
		_, _ = io.WriteString(conn, `{"type":"auth_ok","session_id":"session-test"}`+"\n")
		_, _ = io.Copy(io.Discard, conn)
	}()
	return listener.Addr().String()
}

func startNetworkTestUDP(t *testing.T) string {
	t.Helper()
	addr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, clientAddr, err := conn.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			var message struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(buffer[:n], &message) != nil {
				continue
			}
			var response string
			switch message.Type {
			case "subscribe":
				response = `{"type":"subscribed"}`
			case "unsubscribe":
				response = `{"type":"unsubscribed"}`
			}
			if response != "" {
				_, _ = conn.WriteToUDP([]byte(response), clientAddr)
			}
		}
	}()
	return conn.LocalAddr().String()
}

func waitForConnectionState(t *testing.T, app *tui.App, wantUDP bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := app.ConnectionStatus.Snapshot()
		if snapshot.TCP && snapshot.UDP == wantUDP {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("connections did not reach TCP up and UDP=%v: %+v", wantUDP, app.ConnectionStatus.Snapshot())
}
