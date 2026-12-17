// Command backend runs the MangaHub Gin server, TCP progress-sync listener,
// UDP notifier and WebSocket discussion hub in one process.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/admin"
	"mangahub/internal/auth"
	"mangahub/internal/catalogclient"
	"mangahub/internal/config"
	"mangahub/internal/library"
	"mangahub/internal/manga"
	"mangahub/internal/store"
	"mangahub/internal/tcpsync"
	"mangahub/internal/udpnotify"
	"mangahub/internal/ws"
)

const tokenTTL = 24 * time.Hour

func main() {
	cfg := config.Load()
	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET is not set (see .env.example)")
	}

	db, err := store.Open(cfg.BackendDB)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	log.Printf("SQLite database: %s", cfg.BackendDB)

	tokens := auth.NewTokens(cfg.JWTSecret, tokenTTL)
	users := auth.NewUsers(db)

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	api := router.Group("/api")
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	auth.NewHandler(users, tokens, cfg.AdminUsernames).Routes(api)

	// The TCP hub is also the library's Notifier: after a successful
	// progress PUT, the handler asks the hub to push the event.
	hub := tcpsync.NewHub(tokens)

	// TODO(A): swap StaticCatalog for an adapter over B's gRPC catalog client.
	catalog := library.NewStaticCatalog()

	// UDP: bind now so a busy port fails at startup. The same socket
	// receives subscribes and sends the new_chapter broadcasts.
	udpAddr, err := net.ResolveUDPAddr("udp", cfg.UDPAddr)
	if err != nil {
		log.Fatalf("UDP address %q: %v", cfg.UDPAddr, err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		log.Fatalf("UDP listen: %v", err)
	}
	notifier := udpnotify.NewServer(tokens, udpConn)

	protected := api.Group("", auth.RequireAuth(tokens))
	library.NewHandler(library.New(db), catalog, hub).Routes(protected)
	admin.NewHandler(catalog, notifier).Routes(protected)

	catalogClient, err := catalogclient.New(cfg.CatalogAddr)
	if err != nil {
		log.Fatalf("catalog client: %v", err)
	}
	defer func() {
		if err := catalogClient.Close(); err != nil {
			log.Printf("close catalog client: %v", err)
		}
	}()

	mangaHandler, err := manga.NewHandler(catalogClient)
	if err != nil {
		log.Fatalf("manga handler: %v", err)
	}
	mangaHandler.Routes(api)

	wsHub := ws.NewHub()
	wsHandler, err := ws.NewHandler(wsHub)
	if err != nil {
		log.Fatalf("websocket handler: %v", err)
	}
	wsHandler.Routes(router, auth.RequireAuth(tokens))

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ctx is cancelled on Ctrl+C, which triggers a graceful shutdown below.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go wsHub.Run(ctx)

	// Listen before starting goroutines, so a busy port fails at startup.
	tcpLn, err := net.Listen("tcp", cfg.TCPAddr)
	if err != nil {
		log.Fatalf("TCP listen: %v", err)
	}
	go func() {
		log.Printf("TCP progress sync listening on %s", cfg.TCPAddr)
		// Serve closes the listener when ctx is cancelled and returns nil.
		if err := hub.Serve(ctx, tcpLn); err != nil {
			log.Fatalf("TCP server: %v", err)
		}
	}()

	go func() {
		log.Printf("UDP notifications listening on %s", cfg.UDPAddr)
		notifier.Serve(ctx) // closes the socket when ctx is cancelled
	}()

	go func() {
		log.Printf("HTTP listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown: %v", err)
	}
	log.Println("stopped")
}
