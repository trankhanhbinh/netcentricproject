package admin

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
	"mangahub/internal/library"
)

func init() { gin.SetMode(gin.TestMode) }

type fakeCatalog struct{ err error }

func (f fakeCatalog) UpdateChapters(_ context.Context, id string, total int) (library.Manga, error) {
	if f.err != nil {
		return library.Manga{}, f.err
	}
	return library.Manga{ID: id, Title: "One Piece", TotalChapters: total}, nil
}

type fakeNotifier struct {
	calls   int
	chapter int
}

func (f *fakeNotifier) NotifyNewChapter(_, _ string, chapter int) int {
	f.calls++
	f.chapter = chapter
	return 2
}

func TestRelease(t *testing.T) {
	tokens := auth.NewTokens("test-secret", time.Hour)
	userTok, _ := tokens.Issue(auth.Identity{UserID: 1, Username: "alice"})
	adminTok, _ := tokens.Issue(auth.Identity{UserID: 2, Username: "teacher", Admin: true})

	cases := []struct {
		name       string
		catalogErr error
		token      string
		path, body string
		want       int
		wantNotify bool
	}{
		{"success", nil, adminTok, "/api/admin/manga/one-piece/release", `{"chapter":1101}`, http.StatusOK, true},
		{"no token", nil, "", "/api/admin/manga/one-piece/release", `{"chapter":1101}`, http.StatusUnauthorized, false},
		{"not admin", nil, userTok, "/api/admin/manga/one-piece/release", `{"chapter":1101}`, http.StatusForbidden, false},
		{"bad id", nil, adminTok, "/api/admin/manga/One%20Piece/release", `{"chapter":1101}`, http.StatusBadRequest, false},
		{"missing chapter", nil, adminTok, "/api/admin/manga/one-piece/release", `{}`, http.StatusBadRequest, false},
		{"chapter zero", nil, adminTok, "/api/admin/manga/one-piece/release", `{"chapter":0}`, http.StatusBadRequest, false},
		{"unknown manga", library.ErrMangaNotFound, adminTok, "/api/admin/manga/nope/release", `{"chapter":5}`, http.StatusNotFound, false},
		{"not higher", library.ErrInvalidChapters, adminTok, "/api/admin/manga/one-piece/release", `{"chapter":3}`, http.StatusBadRequest, false},
		{"catalog down", library.ErrCatalogUnavailable, adminTok, "/api/admin/manga/one-piece/release", `{"chapter":1101}`, http.StatusServiceUnavailable, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notify := &fakeNotifier{}
			r := gin.New()
			NewHandler(fakeCatalog{err: tc.catalogErr}, notify).Routes(r.Group("/api", auth.RequireAuth(tokens)))

			req := httptest.NewRequest("POST", tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.want {
				t.Fatalf("status = %d %s, want %d", w.Code, w.Body, tc.want)
			}
			if got := notify.calls == 1; got != tc.wantNotify {
				t.Fatalf("notified = %v, want %v (UDP must only follow a successful update)", got, tc.wantNotify)
			}
			if tc.wantNotify && notify.chapter != 1101 {
				t.Fatalf("notified chapter %d, want 1101", notify.chapter)
			}
		})
	}
}
