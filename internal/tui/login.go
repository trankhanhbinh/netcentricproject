package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
)

type LoginScreen struct {
	app             *App
	form            *tview.Form
	username        *tview.InputField
	password        *tview.InputField
	status          *tview.TextView
	onAuthenticated func(string, string)
	onLogout        func()
}

func NewLoginScreen(app *App, onAuthenticated func(string, string), onLogout func()) *LoginScreen {
	screen := &LoginScreen{
		app:      app,
		username: tview.NewInputField().SetLabel("Username: "),
		password: tview.NewInputField().SetLabel("Password: ").SetMaskCharacter('*'),
		status:   tview.NewTextView().SetWordWrap(true),
	}
	screen.form = tview.NewForm().
		AddFormItem(screen.username).
		AddFormItem(screen.password).
		AddButton("Log in", screen.login).
		AddButton("Register", screen.register)
	if onLogout != nil {
		screen.form.AddButton("Log out", screen.logout)
	}
	screen.form.SetBorder(true).SetTitle("Login / Register")
	screen.status.SetBorder(true).SetTitle("Account")
	screen.onAuthenticated = onAuthenticated
	screen.onLogout = onLogout
	return screen
}

func (s *LoginScreen) Primitive() tview.Primitive {
	return tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.form, 8, 0, true).
		AddItem(s.status, 0, 1, false)
}

func (s *LoginScreen) login() {
	username := strings.TrimSpace(s.username.GetText())
	password := s.password.GetText()
	if username == "" || password == "" {
		s.status.SetText("Enter both username and password.")
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		client := s.app.APIClientSnapshot()
		if err := client.Login(ctx, username, password); err != nil {
			message := loginErrorMessage(err)
			s.app.QueueUpdateDraw(func() {
				s.status.SetText(message)
			})
			s.app.Notify(message)
			return
		}
		if client.Token == "" {
			message := "Login response did not contain a token."
			s.app.QueueUpdateDraw(func() {
				s.status.SetText(message)
			})
			s.app.Notify(message)
			return
		}

		s.app.QueueUpdateDraw(func() {
			s.app.SetCurrentUser(username, client.Token)
			s.password.SetText("")
			s.status.SetText("Signed in as " + username)
			if s.onAuthenticated != nil {
				s.onAuthenticated(username, client.Token)
			}
			s.app.Navigate(PageBrowser)
		})
	}()
}

func (s *LoginScreen) register() {
	username := strings.TrimSpace(s.username.GetText())
	password := s.password.GetText()
	if username == "" || password == "" {
		s.status.SetText("Enter both username and password.")
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := s.app.APIClientSnapshot().Register(ctx, username, password)
		if err != nil {
			message := "Registration failed: " + err.Error()
			s.app.QueueUpdateDraw(func() {
				s.status.SetText(message)
			})
			s.app.Notify(message)
			return
		}
		message := "Account created. Select Log in to continue."
		s.app.QueueUpdateDraw(func() {
			s.status.SetText(message)
		})
		s.app.Notify(message)
	}()
}

func (s *LoginScreen) logout() {
	if s.app.CurrentUsername() == "" {
		s.status.SetText("No user is signed in.")
		return
	}
	s.app.ClearCurrentUser()
	if s.onLogout != nil {
		s.onLogout()
	}
	s.status.SetText("Signed out.")
	s.app.Navigate(PageBrowser)
}

func loginErrorMessage(err error) string {
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.Status == 401 {
		return "Invalid username or password."
	}
	return "Login failed: " + err.Error()
}
