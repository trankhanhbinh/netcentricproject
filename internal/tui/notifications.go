package tui

import (
	"fmt"

	"github.com/rivo/tview"
)

type NotificationsScreen struct {
	app   *App
	list  *tview.List
	items []string
}

func NewNotificationsScreen(app *App) *NotificationsScreen {
	screen := &NotificationsScreen{
		app:  app,
		list: tview.NewList().ShowSecondaryText(false),
	}
	screen.list.SetBorder(true).SetTitle("Notifications")
	screen.list.AddItem("No notifications yet", "", 0, nil)
	return screen
}

func (s *NotificationsScreen) Primitive() tview.Primitive { return s.list }

func (s *NotificationsScreen) AddNotification(message string) {
	s.app.QueueUpdateDraw(func() {
		if len(s.items) == 0 {
			s.list.Clear()
		}
		s.items = append(s.items, message)
		s.list.AddItem(message, "", 0, nil)
	})
}

func (s *NotificationsScreen) AddChapter(title, mangaID string, chapter int) {
	label := title
	if label == "" {
		label = mangaID
	}
	s.AddNotification(fmt.Sprintf("New chapter: %s, chapter %d", label, chapter))
}
