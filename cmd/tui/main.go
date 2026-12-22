package main

import (
	"fmt"
	"log"
	"net"
	"os"

	"mangahub/internal/apiclient"
	"mangahub/internal/config"
	"mangahub/internal/tui"
)

func main() {
	serverConfig := config.Load()
	host := os.Getenv("BACKEND_HOST")
	if host == "" {
		host = "localhost"
	}

	httpAddr, err := clientAddress(host, serverConfig.HTTPAddr)
	if err != nil {
		log.Fatalf("HTTP address: %v", err)
	}
	tcpAddr, err := clientAddress(host, serverConfig.TCPAddr)
	if err != nil {
		log.Fatalf("TCP address: %v", err)
	}
	udpAddr, err := clientAddress(host, serverConfig.UDPAddr)
	if err != nil {
		log.Fatalf("UDP address: %v", err)
	}

	app, err := tui.NewApp(tui.Config{
		BackendURL: "http://" + httpAddr,
		TCPAddr:    tcpAddr,
		UDPAddr:    udpAddr,
	})
	if err != nil {
		log.Fatal(err)
	}

	details := tui.NewDetailsScreen(app)
	browser := tui.NewBrowserScreen(app, details)
	discussion := tui.NewDiscussionScreen(app)
	notifications := tui.NewNotificationsScreen(app)
	var library *tui.LibraryScreen
	updateChapter := tui.NewUpdateChapterScreen(app, func(entry apiclient.LibraryEntry) {
		library.ApplyEntry(entry)
	})
	library = tui.NewLibraryScreen(app, updateChapter.LoadEntry)
	details.SetOnAdded(library.ApplyEntry)
	connections := newUserConnections(app, library, notifications)
	login := tui.NewLoginScreen(app, func(_, token string) {
		library.Clear()
		connections.start(token)
		library.Refresh()
	}, func() {
		connections.stop()
		library.Clear()
	})

	if err := app.Register(tui.PageLogin, login.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageBrowser, browser.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageDetails, details.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageDiscussion, discussion.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageLibrary, library.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageUpdateChapter, updateChapter.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageNotifications, notifications.Primitive()); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageStatus, tui.NewStatusScreen(app)); err != nil {
		log.Fatal(err)
	}
	if err := app.Register(tui.PageHelp, tui.NewHelpScreen()); err != nil {
		log.Fatal(err)
	}

	app.Navigate(tui.PageBrowser)
	browser.Search("")
	defer connections.stop()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func clientAddress(host, listenAddress string) (string, error) {
	_, port, err := net.SplitHostPort(listenAddress)
	if err != nil {
		return "", fmt.Errorf("expected host:port address, got %q: %w", listenAddress, err)
	}
	return net.JoinHostPort(host, port), nil
}
