package tui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/internal/apiclient"
	"mangahub/internal/wsclient"
)

type Page string

const (
	PageLogin         Page = "login"
	PageBrowser       Page = "browser"
	PageDetails       Page = "details"
	PageLibrary       Page = "library"
	PageUpdateChapter Page = "update-chapter"
	PageDiscussion    Page = "discussion"
	PageNotifications Page = "notifications"
	PageStatus        Page = "status"
	PageHelp          Page = "help"
)

type Config struct {
	BackendURL   string
	WebSocketURL string
	TCPAddr      string
	UDPAddr      string
}

type App struct {
	Pages            *tview.Pages
	APIClient        *apiclient.Client
	ConnectionStatus *ConnectionStatus

	tviewApp *tview.Application
	header   *tview.TextView
	notice   *tview.TextView
	status   *tview.TextView
	config   Config

	stateMu     sync.RWMutex
	currentUser string
	running     atomic.Bool

	wsMu         sync.RWMutex
	wsClient     *wsclient.Client
	wsCancel     context.CancelFunc
	wsGeneration uint64
	wsHandler    func(wsclient.Event)
}

func NewApp(cfg Config) (*App, error) {
	if cfg.WebSocketURL == "" {
		cfg.WebSocketURL = websocketURL(cfg.BackendURL)
	}
	if cfg.BackendURL == "" || cfg.TCPAddr == "" || cfg.UDPAddr == "" {
		return nil, errors.New("backend URL, TCP address, and UDP address are required")
	}
	if err := validateURL(cfg.BackendURL, "http", "https"); err != nil {
		return nil, fmt.Errorf("backend URL: %w", err)
	}
	if err := validateURL(cfg.WebSocketURL, "ws", "wss"); err != nil {
		return nil, fmt.Errorf("websocket URL: %w", err)
	}

	app := &App{
		Pages:     tview.NewPages(),
		APIClient: apiclient.New(strings.TrimRight(cfg.BackendURL, "/")),
		tviewApp:  tview.NewApplication(),
		header:    tview.NewTextView().SetText("MangaHub"),
		notice:    tview.NewTextView().SetText("F1 Help  F2 Browser  F3 Details  F4 Library  F5 Update  F6 Discussion  F7 Notifications  F8 Status  F9 Login  Ctrl+Q Quit"),
		config:    cfg,
	}
	app.ConnectionStatus = newConnectionStatus(app)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(app.header, 1, 0, false).
		AddItem(app.Pages, 0, 1, true).
		AddItem(app.notice, 1, 0, false)
	app.tviewApp.SetInputCapture(app.captureKey)
	app.tviewApp.SetRoot(root, true)
	return app, nil
}

func (a *App) Register(page Page, primitive tview.Primitive) error {
	if page == "" {
		return errors.New("page name is required")
	}
	if primitive == nil {
		return fmt.Errorf("page %q primitive is required", page)
	}
	if a.Pages.HasPage(string(page)) {
		return fmt.Errorf("page %q is already registered", page)
	}
	a.Pages.AddPage(string(page), primitive, true, false)
	return nil
}

func (a *App) Navigate(page Page) {
	if !a.Pages.HasPage(string(page)) {
		a.Notify(fmt.Sprintf("Screen %q is not registered yet", page))
		return
	}
	a.Pages.SwitchToPage(string(page))
}

func (a *App) SetFocus(primitive tview.Primitive) {
	if primitive != nil {
		a.tviewApp.SetFocus(primitive)
	}
}

func (a *App) SetCurrentUser(username, token string) {
	a.stateMu.Lock()
	a.currentUser = username
	a.APIClient.Token = token
	a.APIClient.SessionID = ""
	a.stateMu.Unlock()
	a.updateLater(a.refreshHeader)
}

func (a *App) ClearCurrentUser() {
	a.stateMu.Lock()
	a.currentUser = ""
	a.APIClient.Token = ""
	a.APIClient.SessionID = ""
	a.stateMu.Unlock()
	a.DisconnectWS()
	a.ConnectionStatus.SetTCP(false, "")
	a.ConnectionStatus.SetUDP(false)
	a.updateLater(a.refreshHeader)
}

func (a *App) CurrentUsername() string {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.currentUser
}

func (a *App) APIClientSnapshot() *apiclient.Client {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	copy := *a.APIClient
	return &copy
}

func (a *App) BackendURL() string { return a.config.BackendURL }
func (a *App) TCPAddr() string    { return a.config.TCPAddr }
func (a *App) UDPAddr() string    { return a.config.UDPAddr }

func (a *App) QueueUpdateDraw(update func()) {
	if update == nil {
		return
	}
	if !a.running.Load() {
		update()
		return
	}
	a.tviewApp.QueueUpdateDraw(update)
}

func (a *App) Notify(message string) {
	a.updateLater(func() { a.notice.SetText(message) })
}

func (a *App) ConnectWS(token string) {
	a.wsMu.Lock()
	if a.wsCancel != nil {
		a.wsCancel()
	}
	if a.wsClient != nil {
		_ = a.wsClient.Close()
	}
	a.wsGeneration++
	generation := a.wsGeneration
	ctx, cancel := context.WithCancel(context.Background())
	a.wsCancel = cancel
	a.wsClient = nil
	a.wsMu.Unlock()
	a.ConnectionStatus.SetWS(false)

	go func() {
		client, err := wsclient.Dial(ctx, a.config.WebSocketURL, token)
		if err != nil {
			if ctx.Err() == nil {
				a.Notify("WebSocket connection failed: " + err.Error())
			}
			return
		}

		a.wsMu.Lock()
		if generation != a.wsGeneration || ctx.Err() != nil {
			a.wsMu.Unlock()
			_ = client.Close()
			return
		}
		a.wsClient = client
		a.wsMu.Unlock()

		err = client.Run(ctx, func(event wsclient.Event) {
			a.QueueUpdateDraw(func() {
				a.wsMu.RLock()
				handler := a.wsHandler
				a.wsMu.RUnlock()
				if handler != nil {
					handler(event)
				}
			})
		}, func(connected bool) {
			a.wsMu.RLock()
			current := generation == a.wsGeneration
			a.wsMu.RUnlock()
			if current {
				a.ConnectionStatus.SetWS(connected)
			}
		})
		if err != nil && ctx.Err() == nil {
			a.Notify("WebSocket disconnected: " + err.Error())
		}
	}()
}

func (a *App) DisconnectWS() {
	a.wsMu.Lock()
	a.wsGeneration++
	cancel, client := a.wsCancel, a.wsClient
	a.wsCancel = nil
	a.wsClient = nil
	a.wsMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if client != nil {
		_ = client.Close()
	}
	a.ConnectionStatus.SetWS(false)
}

func (a *App) SetWSHandler(handler func(wsclient.Event)) {
	a.wsMu.Lock()
	a.wsHandler = handler
	a.wsMu.Unlock()
}

func (a *App) JoinWS(room string) error {
	a.wsMu.RLock()
	client := a.wsClient
	a.wsMu.RUnlock()
	if client == nil || !client.IsConnected() {
		return errors.New("websocket is not connected")
	}
	return client.Join(room)
}

func (a *App) SendWSMessage(room, text string) error {
	a.wsMu.RLock()
	client := a.wsClient
	a.wsMu.RUnlock()
	if client == nil || !client.IsConnected() {
		return errors.New("websocket is not connected")
	}
	return client.SendMessage(room, text)
}

func (a *App) RefreshHealth(ctx context.Context) error {
	status, err := a.APIClientSnapshot().Health(ctx)
	if err != nil {
		a.ConnectionStatus.SetHTTP(false)
		a.ConnectionStatus.SetCatalog("unknown")
		return err
	}
	a.ConnectionStatus.SetHTTP(true)
	if status.Catalog == "" {
		a.ConnectionStatus.SetCatalog("not reported")
	} else {
		a.ConnectionStatus.SetCatalog(status.Catalog)
	}
	return nil
}

func (a *App) Run() error {
	a.running.Store(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if err := a.RefreshHealth(ctx); err != nil {
			a.Notify("Backend health check failed: " + err.Error())
		}
	}()
	err := a.tviewApp.Run()
	a.running.Store(false)
	a.DisconnectWS()
	if err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

func (a *App) Stop() {
	a.running.Store(false)
	a.DisconnectWS()
	a.tviewApp.Stop()
}

func (a *App) captureKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyF1:
		a.Navigate(PageHelp)
		return nil
	case tcell.KeyF2:
		a.Navigate(PageBrowser)
		return nil
	case tcell.KeyF3:
		a.Navigate(PageDetails)
		return nil
	case tcell.KeyF4:
		a.Navigate(PageLibrary)
		return nil
	case tcell.KeyF5:
		a.Navigate(PageUpdateChapter)
		return nil
	case tcell.KeyF6:
		a.Navigate(PageDiscussion)
		return nil
	case tcell.KeyF7:
		a.Navigate(PageNotifications)
		return nil
	case tcell.KeyF8:
		a.Navigate(PageStatus)
		return nil
	case tcell.KeyF9:
		a.Navigate(PageLogin)
		return nil
	case tcell.KeyCtrlQ:
		a.Stop()
		return nil
	default:
		return event
	}
}

func (a *App) refreshHeader() {
	username := a.CurrentUsername()
	if username == "" {
		a.header.SetText("MangaHub")
		return
	}
	a.header.SetText("MangaHub - " + username)
}

func (a *App) updateLater(update func()) {
	if a.running.Load() {
		go a.QueueUpdateDraw(update)
		return
	}
	update()
}

func websocketURL(backendURL string) string {
	u, err := url.Parse(backendURL)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return ""
	}
	u.Path = "/ws"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func validateURL(raw string, schemes ...string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("must be an absolute URL with a host")
	}
	for _, scheme := range schemes {
		if u.Scheme == scheme {
			return nil
		}
	}
	return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
}
