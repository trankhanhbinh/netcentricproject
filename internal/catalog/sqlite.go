package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound        = errors.New("manga not found")
	ErrInvalidID       = errors.New("invalid manga id")
	ErrInvalidChapters = errors.New("total chapters must be non-negative and greater than current total")
)

const schema = `
CREATE TABLE IF NOT EXISTS manga (
    id             TEXT PRIMARY KEY,
    title          TEXT NOT NULL,
    author         TEXT NOT NULL DEFAULT '',
    genres_json    TEXT NOT NULL DEFAULT '[]',
    status         TEXT NOT NULL CHECK (status IN ('ONGOING', 'COMPLETED', 'HIATUS', 'CANCELLED')),
    total_chapters INTEGER NOT NULL CHECK (total_chapters >= 0),
    description    TEXT NOT NULL DEFAULT ''
);
`

// Repository stores catalog records in its own SQLite database.
type Repository struct {
	db *sql.DB
}

// Open creates or opens the catalog database and applies its schema.
func Open(path string) (*Repository, error) {
	if path == "" {
		return nil, errors.New("catalog database path is required")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create catalog database directory: %w", err)
		}
	}

	dsn := path
	if path != ":memory:" {
		dsn = "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open catalog database: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create catalog schema: %w", err)
	}
	return &Repository{db: db}, nil
}

// Close closes the underlying SQLite database.
func (r *Repository) Close() error {
	return r.db.Close()
}

// DB exposes the database handle for health checks and integration tests.
func (r *Repository) DB() *sql.DB {
	return r.db
}

// Seed inserts the demo catalog records without overwriting existing records.
func (r *Repository) Seed(ctx context.Context, items []Manga) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin catalog seed: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO manga (id, title, author, genres_json, status, total_chapters, description)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING
	`)
	if err != nil {
		return fmt.Errorf("prepare catalog seed: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		if !ValidMangaID(item.ID) {
			return fmt.Errorf("seed manga %q: %w", item.ID, ErrInvalidID)
		}
		if item.Status == StatusUnspecified || !validStatus(item.Status) {
			return fmt.Errorf("seed manga %q: invalid status %q", item.ID, item.Status)
		}
		if item.TotalChapters < 0 {
			return fmt.Errorf("seed manga %q: negative total chapters", item.ID)
		}
		genres, err := json.Marshal(item.Genres)
		if err != nil {
			return fmt.Errorf("encode genres for %q: %w", item.ID, err)
		}
		if _, err := stmt.ExecContext(ctx, item.ID, item.Title, item.Author, string(genres), string(item.Status), item.TotalChapters, item.Description); err != nil {
			return fmt.Errorf("insert seed manga %q: %w", item.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit catalog seed: %w", err)
	}
	return nil
}

// Search returns title/author substring matches, sorted by title and capped at limit.
// A blank query returns the full catalog up to the requested limit.
func (r *Repository) Search(ctx context.Context, query string, limit int) ([]Manga, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query = strings.TrimSpace(query)
	var rows *sql.Rows
	var err error
	if query == "" {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, title, author, genres_json, status, total_chapters, description
			FROM manga
			ORDER BY lower(title) ASC, id ASC
			LIMIT ?
		`, limit)
	} else {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, title, author, genres_json, status, total_chapters, description
			FROM manga
			WHERE instr(lower(title), lower(?)) > 0
			   OR instr(lower(author), lower(?)) > 0
			ORDER BY lower(title) ASC, id ASC
			LIMIT ?
		`, query, query, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("search catalog: %w", err)
	}
	defer rows.Close()

	items := make([]Manga, 0)
	for rows.Next() {
		item, err := scanManga(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read catalog search results: %w", err)
	}
	return items, nil
}

// Get returns one manga record by ID.
func (r *Repository) Get(ctx context.Context, id string) (Manga, error) {
	if !ValidMangaID(id) {
		return Manga{}, ErrInvalidID
	}
	row := r.db.QueryRowContext(ctx, `
		SELECT id, title, author, genres_json, status, total_chapters, description
		FROM manga WHERE id = ?
	`, id)
	item, err := scanManga(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Manga{}, ErrNotFound
	}
	if err != nil {
		return Manga{}, err
	}
	return item, nil
}

// UpdateChapters sets the absolute chapter total. It never increments the value.
func (r *Repository) UpdateChapters(ctx context.Context, id string, total int32) (Manga, error) {
	if !ValidMangaID(id) {
		return Manga{}, ErrInvalidID
	}
	if total < 0 {
		return Manga{}, ErrInvalidChapters
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Manga{}, fmt.Errorf("begin chapter update: %w", err)
	}
	defer tx.Rollback()

	var current int32
	if err := tx.QueryRowContext(ctx, `SELECT total_chapters FROM manga WHERE id = ?`, id).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Manga{}, ErrNotFound
		}
		return Manga{}, fmt.Errorf("read current chapter total: %w", err)
	}
	if total <= current {
		return Manga{}, ErrInvalidChapters
	}
	if _, err := tx.ExecContext(ctx, `UPDATE manga SET total_chapters = ? WHERE id = ?`, total, id); err != nil {
		return Manga{}, fmt.Errorf("update chapter total: %w", err)
	}

	row := tx.QueryRowContext(ctx, `
		SELECT id, title, author, genres_json, status, total_chapters, description
		FROM manga WHERE id = ?
	`, id)
	item, err := scanManga(row)
	if err != nil {
		return Manga{}, err
	}
	if err := tx.Commit(); err != nil {
		return Manga{}, fmt.Errorf("commit chapter update: %w", err)
	}
	return item, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanManga(row scanner) (Manga, error) {
	var item Manga
	var genresJSON string
	var status string
	if err := row.Scan(&item.ID, &item.Title, &item.Author, &genresJSON, &status, &item.TotalChapters, &item.Description); err != nil {
		return Manga{}, err
	}
	if err := json.Unmarshal([]byte(genresJSON), &item.Genres); err != nil {
		return Manga{}, fmt.Errorf("decode genres for %q: %w", item.ID, err)
	}
	if item.Genres == nil {
		item.Genres = []string{}
	}
	item.Status = Status(status)
	return item, nil
}

func validStatus(status Status) bool {
	switch status {
	case StatusOngoing, StatusCompleted, StatusHiatus, StatusCancelled:
		return true
	default:
		return false
	}
}
