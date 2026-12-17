package tui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/internal/wsclient"
)

type DiscussionScreen struct {
	app        *App
	root       *tview.Flex
	chat       *tview.TextView
	room       *tview.InputField
	message    *tview.InputField
	joinButton *tview.Button
	sendButton *tview.Button
}

func NewDiscussionScreen(app *App) *DiscussionScreen {
	screen := &DiscussionScreen{
		app:        app,
		chat:       tview.NewTextView().SetDynamicColors(false).SetWordWrap(true),
		room:       tview.NewInputField().SetLabel("Room: ").SetText("general"),
		message:    tview.NewInputField().SetLabel("Message: "),
		joinButton: tview.NewButton("Join Room"),
		sendButton: tview.NewButton("Send"),
	}
	screen.chat.SetBorder(true).SetTitle("Discussion")
	screen.joinButton.SetSelectedFunc(screen.join)
	screen.sendButton.SetSelectedFunc(screen.send)
	screen.room.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			screen.join()
		}
	})
	screen.message.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			screen.send()
		}
	})
	actions := tview.NewFlex().
		AddItem(screen.joinButton, 0, 1, false).
		AddItem(screen.sendButton, 0, 1, false)
	screen.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(screen.room, 1, 0, true).
		AddItem(screen.chat, 0, 1, false).
		AddItem(screen.message, 1, 0, false).
		AddItem(actions, 1, 0, false)
	screen.root.SetInputCapture(screen.captureKey)
	app.SetWSHandler(screen.handleEvent)
	return screen
}

func (s *DiscussionScreen) Primitive() tview.Primitive {
	return s.root
}

func (s *DiscussionScreen) captureKey(event *tcell.EventKey) *tcell.EventKey {
	if event.Key() != tcell.KeyTab && event.Key() != tcell.KeyBacktab {
		return event
	}
	focusable := []tview.Primitive{s.room, s.chat, s.message, s.joinButton, s.sendButton}
	current := -1
	for index, primitive := range focusable {
		if primitive.HasFocus() {
			current = index
			break
		}
	}
	if current < 0 {
		return event
	}
	direction := 1
	if event.Key() == tcell.KeyBacktab {
		direction = -1
	}
	next := (current + direction + len(focusable)) % len(focusable)
	s.app.SetFocus(focusable[next])
	return nil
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
