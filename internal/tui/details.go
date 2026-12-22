package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
)

type DetailsScreen struct {
	app      *App
	root     *tview.Flex
	view     *tview.TextView
	form     *tview.Form
	selected apiclient.Manga
	onAdded  func(apiclient.LibraryEntry)
}

func NewDetailsScreen(app *App) *DetailsScreen {
	screen := &DetailsScreen{
		app:  app,
		view: tview.NewTextView().SetWordWrap(true),
		form: tview.NewForm(),
	}
	screen.view.SetBorder(true).SetTitle("Manga Details")
	screen.form.AddButton("Add to My Library", screen.addToLibrary)
	screen.form.AddButton("Back to Browser", func() { app.Navigate(PageBrowser) })
	screen.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(screen.view, 0, 1, true).
		AddItem(screen.form, 3, 0, false)
	screen.root.SetInputCapture(screen.captureKey)
	return screen
}

// SetOnAdded sets what runs, on the UI goroutine, after a manga was added to
// the library, so the library screen can show it without another request.
func (s *DetailsScreen) SetOnAdded(onAdded func(apiclient.LibraryEntry)) {
	s.onAdded = onAdded
}

func (s *DetailsScreen) Primitive() tview.Primitive {
	return s.root
}

func (s *DetailsScreen) captureKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyTab:
		if s.view.HasFocus() {
			s.app.SetFocus(s.form)
			s.form.SetFocus(0)
			return nil
		}
	case tcell.KeyBacktab:
		if s.form.HasFocus() {
			s.app.SetFocus(s.view)
			return nil
		}
	}
	return event
}

func (s *DetailsScreen) Load(id string) {
	s.app.updateLater(func() { s.view.SetText("Loading manga details...") })
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		item, err := s.app.APIClientSnapshot().GetManga(ctx, id)
		s.app.QueueUpdateDraw(func() {
			if err != nil {
				s.view.SetText("Unable to load manga details.\n" + err.Error())
				s.app.Notify("Manga details failed: " + err.Error())
				return
			}
			s.selected = item
			s.view.SetText(formatManga(item))
		})
	}()
}

func (s *DetailsScreen) addToLibrary() {
	id := s.selected.ID
	if id == "" {
		s.app.Notify("Select a manga before adding it to your library")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		entry, err := s.app.APIClientSnapshot().AddToLibrary(ctx, id, "")
		if err != nil {
			var apiErr *apiclient.APIError
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
				s.app.Notify("Log in first with F9 to add manga to your library.")
				return
			}
			s.app.Notify("Add to library failed: " + err.Error())
			return
		}
		s.app.QueueUpdateDraw(func() {
			if s.onAdded != nil {
				s.onAdded(entry)
			}
			s.app.Notify("Added to your library")
		})
	}()
}

func formatManga(item apiclient.Manga) string {
	return fmt.Sprintf(
		"%s\n\nID: %s\nAuthor: %s\nStatus: %s\nChapters: %d\nGenres: %s\n\n%s",
		item.Title, item.ID, item.Author, item.Status, item.TotalChapters,
		strings.Join(item.Genres, ", "), item.Description,
	)
}
