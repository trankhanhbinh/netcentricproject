package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
)

type LibraryScreen struct {
	app      *App
	root     *tview.Flex
	list     *tview.List
	actions  *tview.Form
	entries  []apiclient.LibraryEntry
	onUpdate func(apiclient.LibraryEntry)
}

func NewLibraryScreen(app *App, onUpdate func(apiclient.LibraryEntry)) *LibraryScreen {
	screen := &LibraryScreen{
		app:      app,
		list:     tview.NewList().ShowSecondaryText(true),
		onUpdate: onUpdate,
	}
	screen.list.SetBorder(true).SetTitle("My Library")
	screen.list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		screen.updateSelected(index)
	})
	screen.actions = tview.NewForm().
		AddButton("Refresh", screen.Refresh).
		AddButton("Update Selected", func() {
			screen.updateSelected(screen.list.GetCurrentItem())
		})
	screen.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(screen.list, 0, 1, true).
		AddItem(screen.actions, 3, 0, false)
	screen.root.SetInputCapture(screen.captureKey)
	screen.showEntries()
	return screen
}

func (s *LibraryScreen) Primitive() tview.Primitive { return s.root }

// captureKey lets Tab leave the list for the buttons and Shift+Tab return.
// Without it the list uses Tab to move its selection (the arrows still do).
func (s *LibraryScreen) captureKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyTab:
		if s.list.HasFocus() {
			s.actions.SetFocus(0)
			s.app.SetFocus(s.actions)
			return nil
		}
	case tcell.KeyBacktab:
		if s.actions.HasFocus() {
			s.app.SetFocus(s.list)
			return nil
		}
	}
	return event
}

func (s *LibraryScreen) Clear() {
	s.entries = nil
	s.showEntries()
}

func (s *LibraryScreen) Refresh() {
	if s.app.CurrentUsername() == "" {
		s.app.Notify("Log in first with F9 to view your library.")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		entries, err := s.app.APIClientSnapshot().Library(ctx)
		if err != nil {
			message := "Library refresh failed: " + err.Error()
			s.app.QueueUpdateDraw(func() {
				s.showEntries()
			})
			s.app.Notify(message)
			return
		}
		s.app.QueueUpdateDraw(func() {
			s.entries = entries
			s.showEntries()
			s.app.Notify(fmt.Sprintf("Loaded %d library entries", len(entries)))
		})
	}()
}

func (s *LibraryScreen) ApplyEntry(entry apiclient.LibraryEntry) {
	for index := range s.entries {
		if s.entries[index].MangaID == entry.MangaID {
			s.entries[index] = entry
			s.showEntries()
			return
		}
	}
	s.entries = append([]apiclient.LibraryEntry{entry}, s.entries...)
	s.showEntries()
}

func (s *LibraryScreen) ApplyProgress(mangaID string, chapter int, version int64) {
	for index := range s.entries {
		entry := &s.entries[index]
		if entry.MangaID != mangaID || version <= entry.Version {
			continue
		}
		entry.CurrentChapter = chapter
		entry.Version = version
		s.showEntries()
		return
	}
}

func (s *LibraryScreen) updateSelected(index int) {
	if index < 0 || index >= len(s.entries) {
		s.app.Notify("Select a library entry first.")
		return
	}
	if s.onUpdate == nil {
		s.app.Notify("The Update Chapter screen is not available.")
		return
	}
	s.onUpdate(s.entries[index])
	s.app.Navigate(PageUpdateChapter)
}

func (s *LibraryScreen) showEntries() {
	s.list.Clear()
	if len(s.entries) == 0 {
		s.list.AddItem("Your library is empty", "Add a manga from Details", 0, nil)
		return
	}
	for _, entry := range s.entries {
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = entry.MangaID
		}
		secondary := fmt.Sprintf("%s | chapter %d/%d | version %d",
			entry.Status, entry.CurrentChapter, entry.TotalChapters, entry.Version)
		s.list.AddItem(title, secondary, 0, nil)
	}
}
