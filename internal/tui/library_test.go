package tui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"mangahub/internal/apiclient"
)

func TestAddedMangaAppearsInLibrary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/library" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"manga_id":"one-piece","title":"One Piece","status":"plan-to-read","total_chapters":1100}`)
	}))
	defer srv.Close()

	app := newScreenTestApp(t)
	app.APIClient = apiclient.New(srv.URL)
	library := NewLibraryScreen(app, nil)
	details := NewDetailsScreen(app)
	details.selected = apiclient.Manga{ID: "one-piece"}
	added := make(chan struct{})
	details.SetOnAdded(func(entry apiclient.LibraryEntry) {
		library.ApplyEntry(entry)
		close(added)
	})

	details.addToLibrary()
	select {
	case <-added:
	case <-time.After(3 * time.Second):
		t.Fatal("onAdded was not called")
	}
	if title, _ := library.list.GetItemText(0); title != "One Piece" {
		t.Errorf("library shows %q, want One Piece", title)
	}
}

func TestLibraryTabReachesButtons(t *testing.T) {
	app := newScreenTestApp(t)
	screen := NewLibraryScreen(app, nil)
	app.SetFocus(screen.list)

	if screen.captureKey(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)) != nil {
		t.Error("Tab was passed on to the list")
	}
	if !screen.actions.GetButton(0).HasFocus() {
		t.Error("Tab did not focus Refresh")
	}
	screen.captureKey(tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModNone))
	if !screen.list.HasFocus() {
		t.Error("Shift+Tab did not return to the list")
	}
}
