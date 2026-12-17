package tui

import (
	"net/http/httptest"
	"testing"

	"mangahub/internal/apiclient"
)

func newScreenTestApp(t *testing.T) *App {
	t.Helper()
	server := httptest.NewServer(nil)
	t.Cleanup(server.Close)
	app, err := NewApp(Config{
		BackendURL: server.URL,
		TCPAddr:    "localhost:9090",
		UDPAddr:    "localhost:9091",
	})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestLibraryApplyProgressIgnoresOlderVersions(t *testing.T) {
	screen := NewLibraryScreen(newScreenTestApp(t), nil)
	screen.entries = []apiclient.LibraryEntry{{
		MangaID: "one-piece", CurrentChapter: 25, Version: 3,
	}}

	screen.ApplyProgress("one-piece", 20, 2)
	if got := screen.entries[0]; got.CurrentChapter != 25 || got.Version != 3 {
		t.Fatalf("older progress event changed entry: %+v", got)
	}

	screen.ApplyProgress("one-piece", 26, 4)
	if got := screen.entries[0]; got.CurrentChapter != 26 || got.Version != 4 {
		t.Fatalf("newer progress event not applied: %+v", got)
	}
}

func TestUpdateChapterLoadsLibraryEntry(t *testing.T) {
	screen := NewUpdateChapterScreen(newScreenTestApp(t), nil)
	screen.LoadEntry(apiclient.LibraryEntry{
		MangaID: "one-piece", CurrentChapter: 25, Status: "reading",
	})

	if got := screen.mangaID.GetText(); got != "one-piece" {
		t.Fatalf("manga ID = %q, want one-piece", got)
	}
	if got := screen.chapter.GetText(); got != "25" {
		t.Fatalf("chapter = %q, want 25", got)
	}
	index, status := screen.status.GetCurrentOption()
	if index != 1 || status != "reading" {
		t.Fatalf("status = %d, %q, want 1, reading", index, status)
	}
}

func TestNotificationsAddsUDPChapterAlert(t *testing.T) {
	screen := NewNotificationsScreen(newScreenTestApp(t))
	screen.AddChapter("", "one-piece", 26)

	if len(screen.items) != 1 || screen.items[0] != "New chapter: one-piece, chapter 26" {
		t.Fatalf("notifications = %v", screen.items)
	}
}
