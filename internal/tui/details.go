package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
)

type DetailsScreen struct {
	app      *App
	view     *tview.TextView
	form     *tview.Form
	selected apiclient.Manga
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
	return screen
}

func (s *DetailsScreen) Primitive() tview.Primitive {
	return tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.view, 0, 1, false).
		AddItem(s.form, 3, 0, true)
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
		_, err := s.app.APIClientSnapshot().AddToLibrary(ctx, id, "")
		if err != nil {
			s.app.Notify("Add to library failed: " + err.Error())
			return
		}
		s.app.Notify("Added to your library")
	}()
}

func formatManga(item apiclient.Manga) string {
	return fmt.Sprintf(
		"%s\n\nID: %s\nAuthor: %s\nStatus: %s\nChapters: %d\nGenres: %s\n\n%s",
		item.Title, item.ID, item.Author, item.Status, item.TotalChapters,
		strings.Join(item.Genres, ", "), item.Description,
	)
}
