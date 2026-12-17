package catalogclient_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	catalogv1 "mangahub/gen/catalog/v1"
	"mangahub/internal/catalogclient"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeCatalogServer struct {
	catalogv1.UnimplementedMangaCatalogServer
	getFn    func(context.Context, *catalogv1.GetMangaRequest) (*catalogv1.Manga, error)
	searchFn func(context.Context, *catalogv1.SearchMangaRequest) (*catalogv1.SearchMangaResponse, error)
	updateFn func(context.Context, *catalogv1.UpdateChaptersRequest) (*catalogv1.Manga, error)
}

func (f *fakeCatalogServer) SearchManga(ctx context.Context, req *catalogv1.SearchMangaRequest) (*catalogv1.SearchMangaResponse, error) {
	return f.searchFn(ctx, req)
}
func (f *fakeCatalogServer) GetManga(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
	return f.getFn(ctx, req)
}
func (f *fakeCatalogServer) UpdateChapters(ctx context.Context, req *catalogv1.UpdateChaptersRequest) (*catalogv1.Manga, error) {
	return f.updateFn(ctx, req)
}

func startFakeServer(t *testing.T, impl catalogv1.MangaCatalogServer) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	catalogv1.RegisterMangaCatalogServer(srv, impl)
	go func() { _ = srv.Serve(lis) }()

	stop := func() {
		srv.Stop()
		_ = lis.Close()
	}
	t.Cleanup(stop)
	return lis.Addr().String(), stop
}

func TestNewValidation(t *testing.T) {
	if catalogclient.DefaultTimeout != 2*time.Second {
		t.Fatalf("DefaultTimeout: got %v, want 2s", catalogclient.DefaultTimeout)
	}
	if _, err := catalogclient.New(""); err == nil {
		t.Fatal("expected error for empty target")
	}
	if _, err := catalogclient.New("127.0.0.1:9092", catalogclient.WithTimeout(0)); err == nil {
		t.Fatal("expected error for non-positive timeout")
	}
}

func TestClientHappyPaths(t *testing.T) {
	stub := &fakeCatalogServer{
		searchFn: func(ctx context.Context, req *catalogv1.SearchMangaRequest) (*catalogv1.SearchMangaResponse, error) {
			return &catalogv1.SearchMangaResponse{
				Items: []*catalogv1.Manga{{
					Id: "one-piece", Title: "One Piece", Author: "Eiichiro Oda",
					Genres: []string{"Action"}, Status: catalogv1.MangaStatus_MANGA_STATUS_ONGOING,
					TotalChapters: 1100,
				}},
				Count: 1,
			}, nil
		},
		getFn: func(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
			return &catalogv1.Manga{Id: req.GetId(), Title: "Naruto", Status: catalogv1.MangaStatus_MANGA_STATUS_COMPLETED, TotalChapters: 700}, nil
		},
		updateFn: func(ctx context.Context, req *catalogv1.UpdateChaptersRequest) (*catalogv1.Manga, error) {
			return &catalogv1.Manga{Id: req.GetMangaId(), Title: "One Piece", Status: catalogv1.MangaStatus_MANGA_STATUS_ONGOING, TotalChapters: req.GetTotalChapters()}, nil
		},
	}
	addr, _ := startFakeServer(t, stub)
	client, err := catalogclient.New(addr)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	res, err := client.SearchManga(context.Background(), "one", 20)
	if err != nil || res.Count != 1 || res.Items[0].Status != catalogclient.StatusOngoing {
		t.Fatalf("unexpected SearchManga result: result=%+v err=%v", res, err)
	}
	item, err := client.GetManga(context.Background(), "naruto")
	if err != nil || item.ID != "naruto" || item.Status != catalogclient.StatusCompleted || item.Genres == nil {
		t.Fatalf("unexpected GetManga result: result=%+v err=%v", item, err)
	}
	updated, err := client.UpdateChapters(context.Background(), "one-piece", 1101)
	if err != nil || updated.TotalChapters != 1101 {
		t.Fatalf("unexpected UpdateChapters result: result=%+v err=%v", updated, err)
	}
}

func TestClientErrorMapping(t *testing.T) {
	cases := []struct {
		code     codes.Code
		wantKind error
	}{
		{codes.InvalidArgument, catalogclient.ErrInvalidArgument},
		{codes.NotFound, catalogclient.ErrNotFound},
		{codes.Unavailable, catalogclient.ErrUnavailable},
		{codes.DeadlineExceeded, catalogclient.ErrDeadlineExceeded},
		{codes.Internal, catalogclient.ErrInternal},
	}
	for _, tc := range cases {
		t.Run(tc.code.String(), func(t *testing.T) {
			stub := &fakeCatalogServer{
				getFn: func(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
					return nil, status.Error(tc.code, "boom")
				},
			}
			addr, _ := startFakeServer(t, stub)
			client, err := catalogclient.New(addr)
			if err != nil {
				t.Fatalf("new client: %v", err)
			}
			t.Cleanup(func() { _ = client.Close() })

			_, err = client.GetManga(context.Background(), "one-piece")
			if !errors.Is(err, tc.wantKind) {
				t.Fatalf("errors.Is(%v, %v) = false", err, tc.wantKind)
			}
			var typed *catalogclient.Error
			if !errors.As(err, &typed) {
				t.Fatalf("expected *catalogclient.Error, got %T", err)
			}
		})
	}
}

func TestClientDeadlineExceeded(t *testing.T) {
	stub := &fakeCatalogServer{
		getFn: func(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
			select {
			case <-time.After(300 * time.Millisecond):
				return &catalogv1.Manga{Id: req.GetId()}, nil
			case <-ctx.Done():
				return nil, status.FromContextError(ctx.Err()).Err()
			}
		},
	}
	addr, _ := startFakeServer(t, stub)
	client, err := catalogclient.New(addr, catalogclient.WithTimeout(50*time.Millisecond))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.GetManga(context.Background(), "one-piece")
	if !errors.Is(err, catalogclient.ErrDeadlineExceeded) {
		t.Fatalf("expected ErrDeadlineExceeded, got %v", err)
	}
}

func TestClientUnavailableWhenServerDown(t *testing.T) {
	stub := &fakeCatalogServer{
		getFn: func(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
			return &catalogv1.Manga{Id: req.GetId()}, nil
		},
	}
	addr, stop := startFakeServer(t, stub)
	stop()
	client, err := catalogclient.New(addr, catalogclient.WithTimeout(500*time.Millisecond))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.GetManga(context.Background(), "one-piece")
	if !errors.Is(err, catalogclient.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}
