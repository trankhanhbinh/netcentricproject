package tui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/internal/wsclient"
)

type DiscussionScreen struct {
	app     *App
	chat    *tview.TextView
	room    *tview.InputField
	message *tview.InputField
}

func NewDiscussionScreen(app *App) *DiscussionScreen {
	screen := &DiscussionScreen{
		app:     app,
		chat:    tview.NewTextView().SetDynamicColors(false).SetWordWrap(true),
		room:    tview.NewInputField().SetLabel("Room: ").SetText("general"),
		message: tview.NewInputField().SetLabel("Message: "),
	}
	screen.chat.SetBorder(true).SetTitle("Discussion")
	screen.message.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			screen.send()
		}
	})
	app.SetWSHandler(screen.handleEvent)
	return screen
}

func (s *DiscussionScreen) Primitive() tview.Primitive {
	form := tview.NewForm().
		AddFormItem(s.room).
		AddButton("Join Room", s.join).
		AddFormItem(s.message).
		AddButton("Send", s.send)
	return tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.chat, 0, 1, false).
		AddItem(form, 5, 0, true)
}

func (s *DiscussionScreen) join() {
	room := strings.TrimSpace(s.room.GetText())
	go func() {
		if err := s.app.JoinWS(room); err != nil {
			s.app.Notify("Join room failed: " + err.Error())
		}
	}()
}

func (s *DiscussionScreen) send() {
	room := strings.TrimSpace(s.room.GetText())
	text := strings.TrimSpace(s.message.GetText())
	if text == "" {
		s.app.Notify("Enter a message first")
		return
	}
	s.message.SetText("")
	go func() {
		if err := s.app.SendWSMessage(room, text); err != nil {
			s.app.Notify("Send message failed: " + err.Error())
		}
	}()
}

func (s *DiscussionScreen) handleEvent(event wsclient.Event) {
	switch event.Type {
	case "message":
		fmt.Fprintf(s.chat, "[%s] %s: %s\n", event.Timestamp, event.Sender, event.Text)
	case "joined":
		fmt.Fprintf(s.chat, "Joined room %s\n", event.Room)
	case "left":
		fmt.Fprintf(s.chat, "Left room %s\n", event.Room)
	case "error":
		fmt.Fprintf(s.chat, "Error %s: %s\n", event.Code, event.Message)
	}
}
