package library

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
)

func init() { gin.SetMode(gin.TestMode) }

// fakeCatalog knows a fixed set of manga; down=true simulates the gRPC
// service being unreachable.
type fakeCatalog struct {
	manga map[string]Manga
	down  bool
}

func (f *fakeCatalog) GetManga(_ context.Context, id string) (Manga, error) {
	if f.down {
		return Manga{}, ErrCatalogUnavailable
	}
	m, ok := f.manga[id]
	if !ok {
		return Manga{}, ErrMangaNotFound
	}
	return m, nil
}

// fakeNotifier records every PublishProgress call.
type fakeNotifier struct {
	calls []publishCall
}

type publishCall struct {
	userID        int64
	exceptSession string
	entry         Entry
}

func (f *fakeNotifier) PublishProgress(userID int64, except string, e Entry) {
	f.calls = append(f.calls, publishCall{userID, except, e})
}

type testEnv struct {
	router  *gin.Engine
	catalog *fakeCatalog
	notify  *fakeNotifier
	alice   string // bearer header values
	bob     string
	aliceID int64
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db := newTestDB(t)
	tokens := auth.NewTokens("test-secret", time.Hour)

	env := &testEnv{
		catalog: &fakeCatalog{manga: map[string]Manga{
			"one-piece": {ID: "one-piece", Title: "One Piece", TotalChapters: 100},
		}},
		notify: &fakeNotifier{},
	}

	bearer := func(name string) (string, int64) {
		id := newUser(t, db, name)
		tok, err := tokens.Issue(auth.Identity{UserID: id, Username: name})
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + tok, id
	}
	env.alice, env.aliceID = bearer("alice")
	env.bob, _ = bearer("bob")

	env.router = gin.New()
	NewHandler(New(db), env.catalog, env.notify).
		Routes(env.router.Group("/api", auth.RequireAuth(tokens)))
	return env
}

// do sends a request with the given Authorization header (and optional session id).
func (env *testEnv) do(t *testing.T, method, path, body, bearer, session string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	if session != "" {
		req.Header.Set(SessionHeader, session)
	}
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return v
}

func TestRequiresAuth(t *testing.T) {
	env := newTestEnv(t)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/library"},
		{"POST", "/api/library"},
		{"PUT", "/api/library/one-piece/progress"},
	} {
		if w := env.do(t, tc.method, tc.path, `{}`, "", ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", tc.method, tc.path, w.Code)
		}
	}
}

func TestAdd(t *testing.T) {
	env := newTestEnv(t)

	w := env.do(t, "POST", "/api/library", `{"manga_id":"one-piece"}`, env.alice, "")
	if w.Code != http.StatusCreated {
		t.Fatalf("add: got %d %s, want 201", w.Code, w.Body)
	}
	e := decode[Entry](t, w)
	if e.Status != StatusPlanToRead || e.Version != 1 || e.Title != "One Piece" || e.TotalChapters != 100 {
		t.Fatalf("add body = %+v", e)
	}

	cases := []struct {
		name, body string
		want       int
	}{
		{"duplicate", `{"manga_id":"one-piece"}`, http.StatusConflict},
		{"unknown manga", `{"manga_id":"no-such-manga"}`, http.StatusNotFound},
		{"bad status", `{"manga_id":"one-piece","status":"dropped"}`, http.StatusBadRequest},
		{"bad id", `{"manga_id":"One Piece!"}`, http.StatusBadRequest},
		{"bad json", `{`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if w := env.do(t, "POST", "/api/library", tc.body, env.alice, ""); w.Code != tc.want {
			t.Errorf("%s: got %d %s, want %d", tc.name, w.Code, w.Body, tc.want)
		}
	}
}

func TestAddCatalogDown(t *testing.T) {
	env := newTestEnv(t)
	env.catalog.down = true
	w := env.do(t, "POST", "/api/library", `{"manga_id":"one-piece"}`, env.alice, "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", w.Code)
	}
}

func TestUpdateProgress(t *testing.T) {
	env := newTestEnv(t)
	env.do(t, "POST", "/api/library", `{"manga_id":"one-piece"}`, env.alice, "")

	w := env.do(t, "PUT", "/api/library/one-piece/progress",
		`{"current_chapter":25,"status":"reading"}`, env.alice, "sess-1")
	if w.Code != http.StatusOK {
		t.Fatalf("update: got %d %s, want 200", w.Code, w.Body)
	}
	e := decode[Entry](t, w)
	if e.CurrentChapter != 25 || e.Version != 2 || e.Status != StatusReading {
		t.Fatalf("update body = %+v", e)
	}

	if len(env.notify.calls) != 1 {
		t.Fatalf("notifier called %d times, want 1", len(env.notify.calls))
	}
	call := env.notify.calls[0]
	if call.userID != env.aliceID || call.exceptSession != "sess-1" || call.entry.Version != 2 {
		t.Fatalf("notifier call = %+v", call)
	}

	// Chapter 0 and chapter == total are both valid bounds.
	for _, body := range []string{`{"current_chapter":0}`, `{"current_chapter":100}`} {
		if w := env.do(t, "PUT", "/api/library/one-piece/progress", body, env.alice, ""); w.Code != http.StatusOK {
			t.Errorf("%s: got %d %s, want 200", body, w.Code, w.Body)
		}
	}
}

func TestUpdateProgressErrors(t *testing.T) {
	env := newTestEnv(t)
	env.do(t, "POST", "/api/library", `{"manga_id":"one-piece"}`, env.alice, "")

	cases := []struct {
		name, path, body, bearer string
		want                     int
	}{
		{"above total", "/api/library/one-piece/progress", `{"current_chapter":101}`, env.alice, http.StatusBadRequest},
		{"negative", "/api/library/one-piece/progress", `{"current_chapter":-1}`, env.alice, http.StatusBadRequest},
		{"empty body", "/api/library/one-piece/progress", `{}`, env.alice, http.StatusBadRequest},
		{"bad status", "/api/library/one-piece/progress", `{"status":"dropped"}`, env.alice, http.StatusBadRequest},
		{"unknown manga", "/api/library/no-such-manga/progress", `{"current_chapter":1}`, env.alice, http.StatusNotFound},
		{"not in library", "/api/library/one-piece/progress", `{"current_chapter":1}`, env.bob, http.StatusNotFound},
	}
	for _, tc := range cases {
		if w := env.do(t, "PUT", tc.path, tc.body, tc.bearer, ""); w.Code != tc.want {
			t.Errorf("%s: got %d %s, want %d", tc.name, w.Code, w.Body, tc.want)
		}
	}

	if n := len(env.notify.calls); n != 0 {
		t.Fatalf("notifier called %d times after failed updates, want 0", n)
	}
}

func TestListOnlyOwnEntries(t *testing.T) {
	env := newTestEnv(t)
	env.do(t, "POST", "/api/library", `{"manga_id":"one-piece"}`, env.alice, "")

	if got := decode[[]Entry](t, env.do(t, "GET", "/api/library", "", env.bob, "")); len(got) != 0 {
		t.Fatalf("bob's library = %+v, want empty", got)
	}

	got := decode[[]Entry](t, env.do(t, "GET", "/api/library", "", env.alice, ""))
	if len(got) != 1 || got[0].Title != "One Piece" {
		t.Fatalf("alice's library = %+v", got)
	}

	// Catalog down: the list still works, just without titles.
	env.catalog.down = true
	w := env.do(t, "GET", "/api/library", "", env.alice, "")
	got = decode[[]Entry](t, w)
	if w.Code != http.StatusOK || len(got) != 1 || got[0].Title != "" {
		t.Fatalf("catalog down: got %d %+v", w.Code, got)
	}
}
