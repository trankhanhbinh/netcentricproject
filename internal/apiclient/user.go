package apiclient

import (
	"context"
	"net/http"
	"net/url"
)

// The types below mirror the JSON in docs/contract.md §3. They are separate
// from the server's types on purpose, so the TUI does not link Gin or SQLite.

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LibraryEntry is one manga in the user's library.
type LibraryEntry struct {
	MangaID        string `json:"manga_id"`
	Title          string `json:"title"`
	TotalChapters  int    `json:"total_chapters"`
	Status         string `json:"status"`
	CurrentChapter int    `json:"current_chapter"`
	Version        int64  `json:"version"`
	UpdatedAt      string `json:"updated_at"`
}

// Register creates an account. A taken username is an *APIError with Status 409.
func (c *Client) Register(ctx context.Context, username, password string) error {
	return c.do(ctx, http.MethodPost, "/api/auth/register", credentials{username, password}, nil)
}

// Login stores the returned JWT in c.Token for later calls.
func (c *Client) Login(ctx context.Context, username, password string) error {
	var resp struct {
		Token string `json:"token"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/auth/login", credentials{username, password}, &resp); err != nil {
		return err
	}
	c.Token = resp.Token
	return nil
}

// Library returns the logged-in user's library.
func (c *Client) Library(ctx context.Context) ([]LibraryEntry, error) {
	var entries []LibraryEntry
	err := c.do(ctx, http.MethodGet, "/api/library", nil, &entries)
	return entries, err
}

// AddToLibrary adds a manga; status "" means the server default (plan-to-read).
func (c *Client) AddToLibrary(ctx context.Context, mangaID, status string) (LibraryEntry, error) {
	body := struct {
		MangaID string `json:"manga_id"`
		Status  string `json:"status,omitempty"`
	}{mangaID, status}
	var e LibraryEntry
	err := c.do(ctx, http.MethodPost, "/api/library", body, &e)
	return e, err
}

// UpdateProgress changes the chapter and/or status; nil means "leave as is".
// c.SessionID is sent so the server does not push the change back to this
// client's own TCP session.
func (c *Client) UpdateProgress(ctx context.Context, mangaID string, chapter *int, status *string) (LibraryEntry, error) {
	body := struct {
		CurrentChapter *int    `json:"current_chapter,omitempty"`
		Status         *string `json:"status,omitempty"`
	}{chapter, status}
	var e LibraryEntry
	err := c.do(ctx, http.MethodPut, "/api/library/"+url.PathEscape(mangaID)+"/progress", body, &e)
	return e, err
}
