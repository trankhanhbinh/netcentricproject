package apiclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
	"mangahub/internal/library"
	"mangahub/internal/store"
)

// recordingNotifier remembers the session id the server was asked to skip.
type recordingNotifier struct{ except []string }

func (r *recordingNotifier) PublishProgress(_ int64, except string, _ library.Entry) {
	r.except = append(r.except, except)
}

// newBackend runs the real auth + library handlers on an httptest server,
// so these tests check that the client matches the server's JSON contract.
func newBackend(t *testing.T) (*httptest.Server, *recordingNotifier) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	tokens := auth.NewTokens("test-secret", time.Hour)
	notify := &recordingNotifier{}
	r := gin.New()
	api := r.Group("/api")
	auth.NewHandler(auth.NewUsers(db), tokens, nil).Routes(api)
	library.NewHandler(library.New(db), library.NewStaticCatalog(), notify).
		Routes(api.Group("", auth.RequireAuth(tokens)))

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv, notify
}

func ptr[T any](v T) *T { return &v }

func TestLoginAndLibraryFlow(t *testing.T) {
	srv, notify := newBackend(t)
	c := New(srv.URL)
	ctx := context.Background()

	if err := c.Register(ctx, "alice", "secret1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Login(ctx, "alice", "secret1"); err != nil {
		t.Fatal(err)
	}
	if c.Token == "" {
		t.Fatal("Login did not store the token")
	}

	e, err := c.AddToLibrary(ctx, "one-piece", "")
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != "plan-to-read" || e.Title != "One Piece" {
		t.Fatalf("added entry = %+v", e)
	}

	c.SessionID = "sess-1"
	e, err = c.UpdateProgress(ctx, "one-piece", ptr(25), nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.CurrentChapter != 25 || e.Version != 2 || e.Status != "plan-to-read" {
		t.Fatalf("updated entry = %+v (status must be unchanged)", e)
	}
	if len(notify.except) != 1 || notify.except[0] != "sess-1" {
		t.Fatalf("X-Session-ID not passed through: %v", notify.except)
	}

	list, err := c.Library(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].CurrentChapter != 25 {
		t.Fatalf("library = %+v", list)
	}
}

func TestAPIErrors(t *testing.T) {
	srv, _ := newBackend(t)
	c := New(srv.URL)
	ctx := context.Background()

	// Not logged in → 401.
	_, err := c.Library(ctx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("Library without login: err = %v, want APIError 401", err)
	}

	c.Register(ctx, "alice", "secret1")
	err = c.Register(ctx, "alice", "secret1")
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict || apiErr.Message == "" {
		t.Fatalf("duplicate register: err = %v, want APIError 409 with message", err)
	}

	if err := c.Login(ctx, "alice", "wrong-pw"); !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("bad login: err = %v, want 401", err)
	}
}

func TestNonJSONErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srv.Close()

	_, err := New(srv.URL).Library(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("err = %v, want APIError 502", err)
	}
}

func TestBackendDown(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	_, err := New(url).Library(context.Background())
	var apiErr *APIError
	if err == nil || errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want a network error (not APIError)", err)
	}
}
