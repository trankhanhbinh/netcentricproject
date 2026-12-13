// Command backend runs the MangaHub Gin server. Later steps add the TCP
// progress-sync and UDP notification listeners to this same process.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
	"mangahub/internal/config"
	"mangahub/internal/store"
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

	// TODO(A): register library and admin routes behind auth.RequireAuth(tokens).
	// TODO(A): start TCP sync listener on cfg.TCPAddr and UDP notifier on cfg.UDPAddr.
	// TODO(B): dial catalog gRPC on cfg.CatalogAddr, register manga and /ws routes.

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ctx is cancelled on Ctrl+C, which triggers a graceful shutdown below.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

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
