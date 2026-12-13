// Package store opens the backend SQLite database and creates its schema.
// The backend owns users and user_library; the manga catalog lives in the
// separate gRPC service and is never read from here.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT    NOT NULL UNIQUE,
	password_hash TEXT    NOT NULL,
	created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS user_library (
	user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	manga_id        TEXT    NOT NULL,
	status          TEXT    NOT NULL CHECK (status IN ('plan-to-read', 'reading', 'completed')),
	current_chapter INTEGER NOT NULL DEFAULT 0 CHECK (current_chapter >= 0),
	updated_at      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	version         INTEGER NOT NULL DEFAULT 1,
	UNIQUE (user_id, manga_id)
);
`

// Open opens (creating if needed) the SQLite file at path and applies the schema.
// Use ":memory:" in tests.
func Open(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	// _pragma parameters are applied by the driver on every new connection.
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// SQLite allows one writer at a time; a single connection avoids
	// "database is locked" errors and keeps ":memory:" as one shared database.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return db, nil
}
