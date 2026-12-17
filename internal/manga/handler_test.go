package manga_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mangahub/internal/catalogclient"
	"mangahub/internal/manga"

	"github.com/gin-gonic/gin"
)

type stubCatalog struct {
	searchCalled bool
	getCalled    bool
	lastQuery    string
	lastLimit    int32
	lastID       string

	searchFn func(context.Context, string, int32) (catalogclient.SearchResult, error)
	getFn    func(context.Context, string) (catalogclient.Manga, error)
}

func (s *stubCatalog) SearchManga(ctx context.Context, query string, limit int32) (catalogclient.SearchResult, error) {
	s.searchCalled = true
	s.lastQuery = query
	s.lastLimit = limit
	return s.searchFn(ctx, query, limit)
}

func (s *stubCatalog) GetManga(ctx context.Context, id string) (catalogclient.Manga, error) {
	s.getCalled = true
	s.lastID = id
	return s.getFn(ctx, id)
}

func newTestRouter(t *testing.T, stub manga.Catalog) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler, err := manga.NewHandler(stub)
	if err != nil {
		t.Fatalf("new manga handler: %v", err)
	}

	router := gin.New()
	handler.Routes(router.Group("/api"))
	return router
}

func TestNewHandler_NilCatalog(t *testing.T) {
	if _, err := manga.NewHandler(nil); err == nil {
		t.Fatal("expected error when catalog client is nil")
	}
}

func TestSearch_HappyPath(t *testing.T) {
	stub := &stubCatalog{
		searchFn: func(ctx context.Context, query string, limit int32) (catalogclient.SearchResult, error) {
			return catalogclient.SearchResult{
				Items: []catalogclient.Manga{{
					ID: "one-piece", Title: "One Piece", Author: "Eiichiro Oda",
					Genres: []string{"Action", "Adventure"}, Status: catalogclient.StatusOngoing,
					TotalChapters: 1100, Description: "Pirates.",
				}},
				Count: 1,
			}, nil
		},
	}

	router := newTestRouter(t, stub)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga?q=one+piece&limit=10", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200 (body=%s)", recorder.Code, recorder.Body.String())
	}
	if !stub.searchCalled || stub.lastQuery != "one piece" || stub.lastLimit != 10 {
		t.Fatalf("unexpected stub call: called=%v q=%q limit=%d", stub.searchCalled, stub.lastQuery, stub.lastLimit)
	}

	var got struct {
		Items []map[string]any `json:"items"`
		Count int              `json:"count"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Count != 1 || len(got.Items) != 1 {
		t.Fatalf("unexpected count/items: %+v", got)
	}
	item := got.Items[0]
	if item["id"] != "one-piece" || item["status"] != "ONGOING" || item["total_chapters"] != float64(1100) {
		t.Fatalf("unexpected item payload: %+v", item)
	}
}

func TestSearch_EmptyResultJSON(t *testing.T) {
	stub := &stubCatalog{
		searchFn: func(context.Context, string, int32) (catalogclient.SearchResult, error) {
			return catalogclient.SearchResult{}, nil
		},
	}

	router := newTestRouter(t, stub)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga?q=missing", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", recorder.Code)
	}
	if recorder.Body.String() != `{"items":[],"count":0}` {
		t.Fatalf("body: got %s, want {\"items\":[],\"count\":0}", recorder.Body.String())
	}
}

func TestSearch_LimitNormalization(t *testing.T) {
	cases := []struct {
		name      string
		target    string
		wantLimit int32
	}{
		{"omitted", "/api/manga", 20},
		{"empty", "/api/manga?limit=", 20},
		{"whitespace", "/api/manga?limit=%20%20", 20},
		{"zero", "/api/manga?limit=0", 20},
		{"capped", "/api/manga?limit=250", 100},
		{"exact", "/api/manga?limit=35", 35},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubCatalog{
				searchFn: func(context.Context, string, int32) (catalogclient.SearchResult, error) {
					return catalogclient.SearchResult{}, nil
				},
			}
			router := newTestRouter(t, stub)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.target, nil))

			if recorder.Code != http.StatusOK {
				t.Fatalf("status: got %d, want 200", recorder.Code)
			}
			if stub.lastLimit != tc.wantLimit {
				t.Fatalf("limit passed to catalog: got %d, want %d", stub.lastLimit, tc.wantLimit)
			}
		})
	}
}

func TestSearch_InvalidLimit(t *testing.T) {
	cases := []string{
		"/api/manga?limit=-1",
		"/api/manga?limit=abc",
		"/api/manga?limit=1.5",
		"/api/manga?limit=9999999999999999999999",
	}

	for _, target := range cases {
		t.Run(target, func(t *testing.T) {
			stub := &stubCatalog{
				searchFn: func(context.Context, string, int32) (catalogclient.SearchResult, error) {
					t.Fatal("catalog must not be called for invalid limit")
					return catalogclient.SearchResult{}, nil
				},
			}
			router := newTestRouter(t, stub)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want 400", recorder.Code)
			}
			if stub.searchCalled {
				t.Fatal("expected searchCalled to be false")
			}
			if recorder.Body.String() != `{"error":"invalid_limit"}` {
				t.Fatalf("body: got %s, want {\"error\":\"invalid_limit\"}", recorder.Body.String())
			}
		})
	}
}

func TestGet_HappyPathAndNilGenres(t *testing.T) {
	stub := &stubCatalog{
		getFn: func(ctx context.Context, id string) (catalogclient.Manga, error) {
			return catalogclient.Manga{
				ID: id, Title: "Naruto", Author: "Masashi Kishimoto",
				Status: catalogclient.StatusCompleted, TotalChapters: 700, Description: "Ninja.",
			}, nil
		},
	}

	router := newTestRouter(t, stub)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga/naruto", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", recorder.Code)
	}
	if !stub.getCalled || stub.lastID != "naruto" {
		t.Fatalf("unexpected stub call: called=%v id=%q", stub.getCalled, stub.lastID)
	}
	if !strings.Contains(recorder.Body.String(), `"genres":[]`) {
		t.Fatalf("expected empty JSON array for genres, got %s", recorder.Body.String())
	}
}

func TestGet_MalformedID(t *testing.T) {
	cases := []string{"Bad_ID", "UPPER", strings.Repeat("a", 65)}
	for _, id := range cases {
		t.Run(id, func(t *testing.T) {
			stub := &stubCatalog{
				getFn: func(context.Context, string) (catalogclient.Manga, error) {
					t.Fatal("catalog must not be called for malformed id")
					return catalogclient.Manga{}, nil
				},
			}
			router := newTestRouter(t, stub)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga/"+id, nil))

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want 400", recorder.Code)
			}
			if stub.getCalled {
				t.Fatal("expected getCalled to be false")
			}
			if recorder.Body.String() != `{"error":"invalid_manga_id"}` {
				t.Fatalf("body: got %s, want {\"error\":\"invalid_manga_id\"}", recorder.Body.String())
			}
		})
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"invalid argument", catalogclient.ErrInvalidArgument, http.StatusBadRequest, `{"error":"invalid_request"}`},
		{"not found", catalogclient.ErrNotFound, http.StatusNotFound, `{"error":"manga_not_found"}`},
		{"unavailable", catalogclient.ErrUnavailable, http.StatusServiceUnavailable, `{"error":"catalog_unavailable"}`},
		{"deadline exceeded", catalogclient.ErrDeadlineExceeded, http.StatusServiceUnavailable, `{"error":"catalog_timeout"}`},
		{"internal", catalogclient.ErrInternal, http.StatusInternalServerError, `{"error":"internal_error"}`},
		{"unexpected", errors.New("sqlite: secret detail"), http.StatusInternalServerError, `{"error":"internal_error"}`},
	}

	for _, tc := range cases {
		t.Run("get/"+tc.name, func(t *testing.T) {
			stub := &stubCatalog{
				getFn: func(context.Context, string) (catalogclient.Manga, error) {
					return catalogclient.Manga{}, tc.err
				},
			}
			router := newTestRouter(t, stub)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga/one-piece", nil))

			if recorder.Code != tc.wantCode {
				t.Fatalf("status: got %d, want %d", recorder.Code, tc.wantCode)
			}
			if recorder.Body.String() != tc.wantBody {
				t.Fatalf("body: got %s, want %s", recorder.Body.String(), tc.wantBody)
			}
		})

		t.Run("search/"+tc.name, func(t *testing.T) {
			stub := &stubCatalog{
				searchFn: func(context.Context, string, int32) (catalogclient.SearchResult, error) {
					return catalogclient.SearchResult{}, tc.err
				},
			}
			router := newTestRouter(t, stub)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/manga?q=one", nil))

			if recorder.Code != tc.wantCode {
				t.Fatalf("status: got %d, want %d", recorder.Code, tc.wantCode)
			}
			if recorder.Body.String() != tc.wantBody {
				t.Fatalf("body: got %s, want %s", recorder.Body.String(), tc.wantBody)
			}
		})
	}
}
