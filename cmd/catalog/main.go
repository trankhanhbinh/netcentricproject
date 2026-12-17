package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	catalogv1 "mangahub/gen/catalog/v1"
	"mangahub/internal/catalog"
	"mangahub/internal/cataloggrpc"

	"google.golang.org/grpc"
)

const (
	defaultListenAddr = ":9092"
	defaultDBPath     = "data/catalog.db"
	seedTimeout       = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Printf("catalog service exited with error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	listenAddr := envOrDefault("CATALOG_LISTEN_ADDR", defaultListenAddr)
	dbPath := envOrDefault("CATALOG_DB", defaultDBPath)

	repo, err := catalog.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open catalog repository: %w", err)
	}
	defer func() {
		if closeErr := repo.Close(); closeErr != nil {
			log.Printf("close catalog repository: %v", closeErr)
		}
	}()

	seedCtx, seedCancel := context.WithTimeout(context.Background(), seedTimeout)
	defer seedCancel()
	if err := repo.Seed(seedCtx, catalog.DemoSeed()); err != nil {
		return fmt.Errorf("seed catalog repository: %w", err)
	}

	srv, err := cataloggrpc.NewServer(repo)
	if err != nil {
		return fmt.Errorf("create catalog gRPC server: %w", err)
	}

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}
	defer lis.Close()

	grpcServer := grpc.NewServer()
	catalogv1.RegisterMangaCatalogServer(grpcServer, srv)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("catalog gRPC server listening on %s (db=%s)", listenAddr, dbPath)
		serveErr <- grpcServer.Serve(lis)
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("serve catalog gRPC: %w", err)
		}
		return nil
	case <-ctx.Done():
		log.Printf("shutting down catalog gRPC server")
	}

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()

	timer := time.NewTimer(shutdownTimeout)
	defer timer.Stop()
	select {
	case <-stopped:
	case <-timer.C:
		log.Printf("graceful shutdown timed out; forcing stop")
		grpcServer.Stop()
		<-stopped
	}

	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve catalog gRPC: %w", err)
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
