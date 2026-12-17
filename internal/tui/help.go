package tui

import (
	"github.com/rivo/tview"
)

func NewHelpScreen() tview.Primitive {
	view := tview.NewTextView().SetWordWrap(true)
	view.SetBorder(true).SetTitle("Help")
	view.SetText(
		"MangaHub\n\n" +
			"F1 Help   F2 Browser   F3 Details   F4 My Library\n" +
			"F5 Update Chapter   F6 Discussion   F7 Notifications   F8 Connection Status\n" +
			"F9 Login   Tab/Shift+Tab moves focus. Ctrl+Q exits.\n\n" +
			"Register or log in before using My Library, Update Chapter, or discussion.",
	)
	return view
}
