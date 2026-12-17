package cataloggrpc_test

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"testing"

	catalogv1 "mangahub/gen/catalog/v1"
	"mangahub/internal/catalog"
	"mangahub/internal/cataloggrpc"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func newTestGRPCClient(t *testing.T, items []catalog.Manga) catalogv1.MangaCatalogClient {
	t.Helper()
	repo, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatalf("open catalog db: %v", err)
	}
	if err := repo.Seed(context.Background(), items); err != nil {
		_ = repo.Close()
		t.Fatalf("seed catalog db: %v", err)
	}

	srvImpl, err := cataloggrpc.NewServer(repo)
	if err != nil {
		_ = repo.Close()
		t.Fatalf("new server: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = repo.Close()
		t.Fatalf("listen: %v", err)
	}

	grpcServer := grpc.NewServer()
	catalogv1.RegisterMangaCatalogServer(grpcServer, srvImpl)
	go func() { _ = grpcServer.Serve(lis) }()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		grpcServer.Stop()
		_ = lis.Close()
		_ = repo.Close()
		t.Fatalf("new grpc client: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		grpcServer.Stop()
		_ = lis.Close()
		_ = repo.Close()
	})
	return catalogv1.NewMangaCatalogClient(conn)
}

func searchTestSeed() []catalog.Manga {
	return []catalog.Manga{
		{
			ID: "one-piece", Title: "One Piece", Author: "Eiichiro Oda",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: catalog.StatusOngoing, TotalChapters: 1100,
			Description: "A pirate adventure about a crew searching for a legendary treasure.",
		},
		{
			ID: "naruto", Title: "Naruto", Author: "Masashi Kishimoto",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: catalog.StatusCompleted, TotalChapters: 700,
			Description: "A young ninja dreams of becoming the leader of his village.",
		},
		{
			ID: "attack-on-titan", Title: "Attack on Titan", Author: "Hajime Isayama",
			Genres: []string{"Action", "Drama", "Dark Fantasy"},
			Status: catalog.StatusCompleted, TotalChapters: 139,
			Description: "Humanity fights for survival behind enormous walls.",
		},
	}
}

func TestSearchManga(t *testing.T) {
	client := newTestGRPCClient(t, searchTestSeed())
	ctx := context.Background()

	resp, err := client.SearchManga(ctx, &catalogv1.SearchMangaRequest{})
	if err != nil {
		t.Fatalf("empty search error: %v", err)
	}
	if resp.GetCount() != 3 || len(resp.GetItems()) != 3 {
		t.Fatalf("expected 3 items, got count=%d len=%d", resp.GetCount(), len(resp.GetItems()))
	}
	wantOrder := []string{"attack-on-titan", "naruto", "one-piece"}
	for i, wantID := range wantOrder {
		if resp.GetItems()[i].GetId() != wantID {
			t.Fatalf("position %d: got %q, want %q", i, resp.GetItems()[i].GetId(), wantID)
		}
	}

	resp, err = client.SearchManga(ctx, &catalogv1.SearchMangaRequest{Query: "EIICHIRO"})
	if err != nil {
		t.Fatalf("author search error: %v", err)
	}
	if resp.GetCount() != 1 || resp.GetItems()[0].GetId() != "one-piece" {
		t.Fatalf("unexpected author search result: %+v", resp)
	}

	resp, err = client.SearchManga(ctx, &catalogv1.SearchMangaRequest{Query: "does-not-exist"})
	if err != nil {
		t.Fatalf("empty match search error: %v", err)
	}
	if resp.GetCount() != 0 || len(resp.GetItems()) != 0 {
		t.Fatalf("expected empty result, got count=%d len=%d", resp.GetCount(), len(resp.GetItems()))
	}

	_, err = client.SearchManga(ctx, &catalogv1.SearchMangaRequest{Limit: -1})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("negative limit: got code %v, want InvalidArgument", status.Code(err))
	}
}

func TestSearchManga_DefaultAndMaxLimit(t *testing.T) {
	bulk := make([]catalog.Manga, 0, 105)
	for i := 1; i <= 105; i++ {
		bulk = append(bulk, catalog.Manga{
			ID: fmt.Sprintf("manga-%03d", i), Title: fmt.Sprintf("Manga %03d", i),
			Author: "Author", Genres: []string{"Action"},
			Status: catalog.StatusOngoing, TotalChapters: 10,
		})
	}
	client := newTestGRPCClient(t, bulk)

	resp, err := client.SearchManga(context.Background(), &catalogv1.SearchMangaRequest{})
	if err != nil {
		t.Fatalf("default limit search error: %v", err)
	}
	if resp.GetCount() != 20 || len(resp.GetItems()) != 20 {
		t.Fatalf("default limit: got count=%d len=%d, want 20", resp.GetCount(), len(resp.GetItems()))
	}

	resp, err = client.SearchManga(context.Background(), &catalogv1.SearchMangaRequest{Limit: 200})
	if err != nil {
		t.Fatalf("max limit search error: %v", err)
	}
	if resp.GetCount() != 100 || len(resp.GetItems()) != 100 {
		t.Fatalf("max limit: got count=%d len=%d, want 100", resp.GetCount(), len(resp.GetItems()))
	}
}

func TestGetManga(t *testing.T) {
	client := newTestGRPCClient(t, catalog.DemoSeed())

	got, err := client.GetManga(context.Background(), &catalogv1.GetMangaRequest{Id: "naruto"})
	if err != nil {
		t.Fatalf("get valid manga error: %v", err)
	}
	if got.GetTitle() != "Naruto" || got.GetTotalChapters() != 700 {
		t.Fatalf("unexpected manga: %+v", got)
	}

	_, err = client.GetManga(context.Background(), &catalogv1.GetMangaRequest{Id: "Bad_ID"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("malformed id: got code %v, want InvalidArgument", status.Code(err))
	}
	_, err = client.GetManga(context.Background(), &catalogv1.GetMangaRequest{Id: "missing-manga"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("missing id: got code %v, want NotFound", status.Code(err))
	}
}

func TestUpdateChapters(t *testing.T) {
	client := newTestGRPCClient(t, catalog.DemoSeed())
	ctx := context.Background()

	updated, err := client.UpdateChapters(ctx, &catalogv1.UpdateChaptersRequest{
		MangaId: "one-piece", TotalChapters: 1101,
	})
	if err != nil {
		t.Fatalf("update chapters error: %v", err)
	}
	if updated.GetTotalChapters() != 1101 {
		t.Fatalf("unexpected updated manga: %+v", updated)
	}

	cases := []struct {
		name string
		req  *catalogv1.UpdateChaptersRequest
		want codes.Code
	}{
		{"equal current", &catalogv1.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 1101}, codes.InvalidArgument},
		{"lower than current", &catalogv1.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 1000}, codes.InvalidArgument},
		{"negative", &catalogv1.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: -1}, codes.InvalidArgument},
		{"malformed id", &catalogv1.UpdateChaptersRequest{MangaId: "Bad_ID", TotalChapters: 1200}, codes.InvalidArgument},
		{"missing manga", &catalogv1.UpdateChaptersRequest{MangaId: "missing-manga", TotalChapters: 10}, codes.NotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.UpdateChapters(ctx, tc.req)
			if status.Code(err) != tc.want {
				t.Fatalf("got code %v, want %v", status.Code(err), tc.want)
			}
		})
	}
}
