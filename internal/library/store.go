package library

import (
	"context"
	"database/sql"
	"errors"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Reading statuses allowed in user_library.status (also enforced by a CHECK
// constraint in the schema).
const (
	StatusPlanToRead = "plan-to-read"
	StatusReading    = "reading"
	StatusCompleted  = "completed"
)

// ValidStatus reports whether s is one of the three allowed statuses.
func ValidStatus(s string) bool {
	return s == StatusPlanToRead || s == StatusReading || s == StatusCompleted
}

var (
	ErrAlreadyInLibrary = errors.New("manga already in library")
	ErrNotInLibrary     = errors.New("manga not in library")
)

// Entry is one manga in a user's library. Title and TotalChapters are not
// stored here: the handler fills them in from the catalog.
type Entry struct {
	MangaID        string `json:"manga_id"`
	Title          string `json:"title"`
	TotalChapters  int    `json:"total_chapters"`
	Status         string `json:"status"`
	CurrentChapter int    `json:"current_chapter"`
	Version        int64  `json:"version"`
	UpdatedAt      string `json:"updated_at"`
}

// Library reads and writes the user_library table. Every method takes the
// user id from the caller (the JWT), never from the request body.
type Library struct {
	db *sql.DB
}

func New(db *sql.DB) *Library { return &Library{db: db} }

const entryColumns = `manga_id, status, current_chapter, version, updated_at`

func scanEntry(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	err := row.Scan(&e.MangaID, &e.Status, &e.CurrentChapter, &e.Version, &e.UpdatedAt)
	return e, err
}

// List returns the user's entries, most recently updated first.
func (l *Library) List(ctx context.Context, userID int64) ([]Entry, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT `+entryColumns+` FROM user_library
		 WHERE user_id = ? ORDER BY updated_at DESC, manga_id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []Entry{} // empty JSON array, not null, when the library is empty
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Add inserts a new entry at chapter 0, version 1. A duplicate is detected
// by the UNIQUE(user_id, manga_id) constraint, not by check-then-insert.
func (l *Library) Add(ctx context.Context, userID int64, mangaID, status string) (Entry, error) {
	e, err := scanEntry(l.db.QueryRowContext(ctx,
		`INSERT INTO user_library (user_id, manga_id, status, current_chapter, version)
		 VALUES (?, ?, ?, 0, 1)
		 RETURNING `+entryColumns,
		userID, mangaID, status,
	))

	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return Entry{}, ErrAlreadyInLibrary
	}
	return e, err
}

// UpdateProgress changes the chapter and/or status (nil = keep the current
// value) and increments version, all in one UPDATE statement. Doing it in
// SQL means two concurrent updates can never produce the same version, which
// a read-then-write in Go could.
func (l *Library) UpdateProgress(ctx context.Context, userID int64, mangaID string, chapter *int, status *string) (Entry, error) {
	e, err := scanEntry(l.db.QueryRowContext(ctx,
		`UPDATE user_library
		 SET current_chapter = COALESCE(?, current_chapter),
		     status          = COALESCE(?, status),
		     version         = version + 1,
		     updated_at      = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE user_id = ? AND manga_id = ?
		 RETURNING `+entryColumns,
		chapter, status, userID, mangaID,
	))

	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotInLibrary
	}
	return e, err
}
