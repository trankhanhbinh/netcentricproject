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

type BrowserScreen struct {
	app     *App
	root    *tview.Flex
	query   *tview.InputField
	list    *tview.List
	results []apiclient.Manga
}

func NewBrowserScreen(app *App, details *DetailsScreen) *BrowserScreen {
	screen := &BrowserScreen{
		app:   app,
		query: tview.NewInputField().SetLabel("Search title or author: "),
		list:  tview.NewList().ShowSecondaryText(true),
	}
	screen.list.SetBorder(true).SetTitle("Manga Browser")
	screen.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(screen.query, 1, 0, true).
		AddItem(screen.list, 0, 1, false)
	screen.root.SetInputCapture(screen.captureKey)
	screen.query.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			screen.Search(screen.query.GetText())
		}
	})
	screen.list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if index < 0 || index >= len(screen.results) {
			return
		}
		details.Load(screen.results[index].ID)
		app.Navigate(PageDetails)
		app.SetFocus(details.view)
	})
	screen.list.AddItem("Search the catalog", "Enter a title or author above", 0, nil)
	return screen
}

func (s *BrowserScreen) Primitive() tview.Primitive {
	return s.root
}

func (s *BrowserScreen) captureKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyTab:
		if s.query.HasFocus() {
			s.app.SetFocus(s.list)
		} else {
			s.app.SetFocus(s.query)
		}
		return nil
	case tcell.KeyBacktab:
		if s.query.HasFocus() {
			s.app.SetFocus(s.list)
		} else {
			s.app.SetFocus(s.query)
		}
		return nil
	case tcell.KeyDown:
		if s.query.HasFocus() {
			s.app.SetFocus(s.list)
			return nil
		}
	case tcell.KeyEscape:
		if s.list.HasFocus() {
			s.app.SetFocus(s.query)
			return nil
		}
	}
	return event
}

func (s *BrowserScreen) Search(query string) {
	query = strings.TrimSpace(query)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		result, err := s.app.APIClientSnapshot().SearchManga(ctx, query)
		s.app.QueueUpdateDraw(func() {
			s.list.Clear()
			s.results = nil
			if err != nil {
				s.list.AddItem("Search failed", err.Error(), 0, nil)
				s.app.Notify("Catalog search failed: " + err.Error())
				return
			}
			s.results = result.Items
			if len(result.Items) == 0 {
				s.list.AddItem("No manga found", "Try another title or author", 0, nil)
				return
			}
			for _, item := range result.Items {
				secondary := fmt.Sprintf("%s | %s | %d chapters", item.Author, item.Status, item.TotalChapters)
				s.list.AddItem(item.Title, secondary, 0, nil)
			}
			s.app.Notify(fmt.Sprintf("Loaded %d matching titles", len(result.Items)))
		})
	}()
}
