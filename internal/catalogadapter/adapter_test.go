package catalogadapter

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"

	catalogv1 "mangahub/gen/catalog/v1"
	"mangahub/internal/admin"
	"mangahub/internal/catalog"
	"mangahub/internal/catalogclient"
	"mangahub/internal/cataloggrpc"
	"mangahub/internal/health"
	"mangahub/internal/library"
)

// Compile-time checks: the adapter fits where cmd/backend plugs it in.
var (
	_ library.Catalog      = (*Adapter)(nil)
	_ admin.ChapterUpdater = (*Adapter)(nil)
	_ health.Pinger        = (*Adapter)(nil)
)

// startCatalog runs Bình's real gRPC catalog (seeded with the demo data) on a
// random port and returns an adapter connected to it through Bình's client.
func startCatalog(t *testing.T) *Adapter {
	t.Helper()
	repo, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	if err := repo.Seed(context.Background(), catalog.DemoSeed()); err != nil {
		t.Fatal(err)
	}
	impl, err := cataloggrpc.NewServer(repo)
	if err != nil {
		t.Fatal(err)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	catalogv1.RegisterMangaCatalogServer(srv, impl)
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)

	return dial(t, lis.Addr().String(), time.Second)
}

func dial(t *testing.T, addr string, timeout time.Duration) *Adapter {
	t.Helper()
	client, err := catalogclient.New(addr, catalogclient.WithTimeout(timeout))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return New(client)
}

func TestGetManga(t *testing.T) {
	a := startCatalog(t)
	ctx := context.Background()

	m, err := a.GetManga(ctx, "one-piece")
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "one-piece" || m.Title == "" || m.TotalChapters <= 0 {
		t.Fatalf("one-piece = %+v", m)
	}

	if _, err := a.GetManga(ctx, "no-such-manga"); !errors.Is(err, library.ErrMangaNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrMangaNotFound", err)
	}
}

func TestUpdateChapters(t *testing.T) {
	a := startCatalog(t)
	ctx := context.Background()

	before, err := a.GetManga(ctx, "naruto")
	if err != nil {
		t.Fatal(err)
	}

	m, err := a.UpdateChapters(ctx, "naruto", before.TotalChapters+1)
	if err != nil || m.TotalChapters != before.TotalChapters+1 {
		t.Fatalf("raise total: %+v, %v", m, err)
	}

	// Same total again is rejected by the catalog with InvalidArgument.
	if _, err := a.UpdateChapters(ctx, "naruto", m.TotalChapters); !errors.Is(err, library.ErrInvalidChapters) {
		t.Fatalf("same total: err = %v, want ErrInvalidChapters", err)
	}
	if _, err := a.UpdateChapters(ctx, "no-such-manga", 5); !errors.Is(err, library.ErrMangaNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrMangaNotFound", err)
	}
	if _, err := a.UpdateChapters(ctx, "naruto", 1<<40); !errors.Is(err, library.ErrInvalidChapters) {
		t.Fatalf("int32 overflow: err = %v, want ErrInvalidChapters", err)
	}
}

func TestPingUp(t *testing.T) {
	if err := startCatalog(t).Ping(context.Background()); err != nil {
		t.Fatalf("Ping = %v, want nil", err)
	}
}

func TestCatalogDown(t *testing.T) {
	// A port where nothing listens.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()

	a := dial(t, addr, 500*time.Millisecond)
	ctx := context.Background()

	if _, err := a.GetManga(ctx, "one-piece"); !errors.Is(err, library.ErrCatalogUnavailable) {
		t.Fatalf("GetManga: err = %v, want ErrCatalogUnavailable", err)
	}
	if _, err := a.UpdateChapters(ctx, "one-piece", 2000); !errors.Is(err, library.ErrCatalogUnavailable) {
		t.Fatalf("UpdateChapters: err = %v, want ErrCatalogUnavailable", err)
	}
	if err := a.Ping(ctx); !errors.Is(err, library.ErrCatalogUnavailable) {
		t.Fatalf("Ping: err = %v, want ErrCatalogUnavailable", err)
	}
}
