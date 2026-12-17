package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"mangahub/internal/tcpsync"
	"mangahub/internal/tui"
	"mangahub/internal/udpnotify"
)

type userConnections struct {
	app           *tui.App
	library       *tui.LibraryScreen
	notifications *tui.NotificationsScreen

	mu         sync.Mutex
	generation uint64
	cancel     context.CancelFunc
	tcp        *tcpsync.Client
	udp        *udpnotify.Client
}

func newUserConnections(app *tui.App, library *tui.LibraryScreen, notifications *tui.NotificationsScreen) *userConnections {
	return &userConnections{app: app, library: library, notifications: notifications}
}

func (s *userConnections) start(token string) {
	s.stop()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.generation++
	generation := s.generation
	s.cancel = cancel
	s.mu.Unlock()

	s.app.ConnectWS(token)
	go s.connectTCP(ctx, generation, token)
	go s.connectUDP(ctx, generation, token)
}

func (s *userConnections) stop() {
	s.mu.Lock()
	s.generation++
	cancel, tcp, udp := s.cancel, s.tcp, s.udp
	s.cancel, s.tcp, s.udp = nil, nil, nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if udp != nil {
		if err := udp.Unsubscribe(); err != nil {
			s.app.Notify("UDP unsubscribe failed: " + err.Error())
		}
		if err := udp.Close(); err != nil {
			s.app.Notify("UDP close failed: " + err.Error())
		}
	}
	if tcp != nil {
		if err := tcp.Close(); err != nil {
			s.app.Notify("TCP close failed: " + err.Error())
		}
	}
	s.app.ConnectionStatus.SetTCP(false, "")
	s.app.ConnectionStatus.SetUDP(false)
	s.app.DisconnectWS()
}

func (s *userConnections) connectTCP(ctx context.Context, generation uint64, token string) {
	dialCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	client, err := tcpsync.Dial(dialCtx, s.app.TCPAddr(), token)
	cancel()
	if err != nil {
		if ctx.Err() == nil && s.isCurrent(generation) {
			s.setTCPStatus(generation, false, "")
			s.app.Notify("TCP progress sync failed: " + err.Error())
		}
		return
	}
	if !s.activateTCP(generation, client) {
		_ = client.Close()
		return
	}

	go func() {
		<-ctx.Done()
		_ = client.Close()
	}()
	err = client.Run(func(message tcpsync.Message) {
		if message.Chapter == nil || !s.isCurrent(generation) {
			return
		}
		s.app.QueueUpdateDraw(func() {
			if s.isCurrent(generation) {
				s.library.ApplyProgress(message.MangaID, *message.Chapter, message.Version)
			}
		})
		s.notifications.AddNotification(fmt.Sprintf(
			"Progress synced: %s, chapter %d (version %d)",
			message.MangaID, *message.Chapter, message.Version,
		))
	})
	s.clearTCP(generation, client)
	if ctx.Err() == nil && s.isCurrent(generation) && !errors.Is(err, context.Canceled) {
		s.setTCPStatus(generation, false, "")
		if err != nil {
			s.app.Notify("TCP progress sync disconnected: " + err.Error())
		}
	}
}

func (s *userConnections) connectUDP(ctx context.Context, generation uint64, token string) {
	client, err := udpnotify.Dial(s.app.UDPAddr(), token)
	if err != nil {
		if ctx.Err() == nil && s.isCurrent(generation) {
			s.setUDPStatus(generation, false)
			s.app.Notify("UDP notifications failed: " + err.Error())
		}
		return
	}
	if !s.storeUDP(generation, client) {
		_ = client.Close()
		return
	}

	go func() {
		err := client.Run(func(message udpnotify.Message) {
			if !s.isCurrent(generation) {
				return
			}
			switch message.Type {
			case udpnotify.TypeSubscribed:
				s.setUDPStatus(generation, true)
			case udpnotify.TypeUnsubscribed:
				s.setUDPStatus(generation, false)
			case udpnotify.TypeNewChapter:
				s.notifications.AddChapter(message.Title, message.MangaID, message.Chapter)
				s.app.Notify(fmt.Sprintf("New chapter: %s chapter %d", message.MangaID, message.Chapter))
			case udpnotify.TypeError:
				s.app.Notify("UDP notification error: " + message.Error)
			}
		})
		s.setUDPStatus(generation, false)
		if err != nil && ctx.Err() == nil && s.isCurrent(generation) {
			s.app.Notify("UDP notifications disconnected: " + err.Error())
		}
	}()

	if err := client.Subscribe(); err != nil {
		s.app.Notify("UDP subscribe failed: " + err.Error())
	}
	go client.KeepSubscribed(ctx, 5*time.Minute)
	go func() {
		<-ctx.Done()
		_ = client.Close()
	}()
}

func (s *userConnections) isCurrent(generation uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return generation == s.generation
}

func (s *userConnections) activateTCP(generation uint64, client *tcpsync.Client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return false
	}
	s.tcp = client
	s.app.ConnectionStatus.SetTCP(true, client.SessionID)
	return true
}

func (s *userConnections) setTCPStatus(generation uint64, connected bool, sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return false
	}
	s.app.ConnectionStatus.SetTCP(connected, sessionID)
	return true
}

func (s *userConnections) setUDPStatus(generation uint64, subscribed bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return false
	}
	s.app.ConnectionStatus.SetUDP(subscribed)
	return true
}

func (s *userConnections) clearTCP(generation uint64, client *tcpsync.Client) {
	s.mu.Lock()
	if generation == s.generation && s.tcp == client {
		s.tcp = nil
	}
	s.mu.Unlock()
}

func (s *userConnections) storeUDP(generation uint64, client *udpnotify.Client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return false
	}
	s.udp = client
	return true
}
