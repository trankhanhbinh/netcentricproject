package apiclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMangaAndHealthMethods(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/manga":
			if r.Method != http.MethodGet || r.URL.Query().Get("q") != "one piece" {
				t.Errorf("search request = %s %s", r.Method, r.URL.RequestURI())
			}
			fmt.Fprint(w, `{"items":[{"id":"one-piece","title":"One Piece","author":"Eiichiro Oda","genres":["Adventure"],"status":"ONGOING","total_chapters":1100,"description":"A pirate adventure."}],"count":1}`)
		case "/api/manga/one-piece":
			fmt.Fprint(w, `{"id":"one-piece","title":"One Piece","author":"Eiichiro Oda","genres":["Adventure"],"status":"ONGOING","total_chapters":1100,"description":"A pirate adventure."}`)
		case "/api/manga/missing":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"manga_not_found"}`)
		case "/api/health":
			fmt.Fprint(w, `{"status":"ok","catalog":"up"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL)
	result, err := client.SearchManga(context.Background(), "one piece")
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 1 || len(result.Items) != 1 || result.Items[0].ID != "one-piece" ||
		result.Items[0].TotalChapters != 1100 {
		t.Fatalf("SearchManga() = %+v", result)
	}

	item, err := client.GetManga(context.Background(), "one-piece")
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != "one-piece" || item.Status != "ONGOING" {
		t.Fatalf("GetManga() = %+v", item)
	}

	_, err = client.GetManga(context.Background(), "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound || apiErr.Message != "manga_not_found" {
		t.Fatalf("GetManga(missing) error = %v, want APIError 404", err)
	}

	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if health.Status != "ok" || health.Catalog != "up" {
		t.Fatalf("Health() = %+v", health)
	}
}
