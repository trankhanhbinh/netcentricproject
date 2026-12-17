package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
)

type UpdateChapterScreen struct {
	app     *App
	root    *tview.Flex
	form    *tview.Form
	mangaID *tview.InputField
	chapter *tview.InputField
	status  *tview.DropDown
	message *tview.TextView
	onSaved func(apiclient.LibraryEntry)
}

func NewUpdateChapterScreen(app *App, onSaved func(apiclient.LibraryEntry)) *UpdateChapterScreen {
	screen := &UpdateChapterScreen{
		app:     app,
		mangaID: tview.NewInputField().SetLabel("Manga ID: "),
		chapter: tview.NewInputField().SetLabel("Current chapter: ").SetAcceptanceFunc(tview.InputFieldInteger),
		status:  tview.NewDropDown().SetLabel("Status: "),
		message: tview.NewTextView().SetWordWrap(true),
		onSaved: onSaved,
	}
	screen.status.SetOptions([]string{"plan-to-read", "reading", "completed"}, nil)
	screen.form = tview.NewForm().
		AddFormItem(screen.mangaID).
		AddFormItem(screen.chapter).
		AddFormItem(screen.status).
		AddButton("Save progress", screen.save).
		AddButton("Back to Library", func() { app.Navigate(PageLibrary) })
	screen.form.SetBorder(true).SetTitle("Update Chapter")
	screen.message.SetBorder(true).SetTitle("Result")
	screen.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(screen.form, 9, 0, true).
		AddItem(screen.message, 0, 1, false)
	return screen
}

func (s *UpdateChapterScreen) Primitive() tview.Primitive { return s.root }

func (s *UpdateChapterScreen) LoadEntry(entry apiclient.LibraryEntry) {
	s.mangaID.SetText(entry.MangaID)
	s.chapter.SetText(strconv.Itoa(entry.CurrentChapter))
	switch entry.Status {
	case "plan-to-read":
		s.status.SetCurrentOption(0)
	case "reading":
		s.status.SetCurrentOption(1)
	case "completed":
		s.status.SetCurrentOption(2)
	}
}

func (s *UpdateChapterScreen) save() {
	mangaID := strings.TrimSpace(s.mangaID.GetText())
	chapter, err := strconv.Atoi(strings.TrimSpace(s.chapter.GetText()))
	if mangaID == "" || err != nil || chapter < 0 {
		s.message.SetText("Enter a manga ID and a non-negative chapter number.")
		return
	}
	if s.app.CurrentUsername() == "" {
		s.message.SetText("Log in first with F9 to update your progress.")
		s.app.Notify("Log in first with F9 to update your progress.")
		return
	}

	chapterValue := chapter
	statusIndex, selectedStatus := s.status.GetCurrentOption()
	var statusValue *string
	if statusIndex >= 0 {
		statusValue = &selectedStatus
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		entry, err := s.app.APIClientSnapshot().UpdateProgress(ctx, mangaID, &chapterValue, statusValue)
		if err != nil {
			message := "Progress update failed: " + err.Error()
			s.app.QueueUpdateDraw(func() {
				s.message.SetText(message)
			})
			s.app.Notify(message)
			return
		}
		s.app.QueueUpdateDraw(func() {
			s.message.SetText(fmt.Sprintf("Saved chapter %d (version %d).", entry.CurrentChapter, entry.Version))
			if s.onSaved != nil {
				s.onSaved(entry)
			}
			s.app.Notify("Reading progress updated.")
			s.app.Navigate(PageLibrary)
		})
	}()
}
