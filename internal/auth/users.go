package auth

import (
	"context"
	"database/sql"
	"errors"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrUsernameTaken = errors.New("username already exists")
	ErrUserNotFound  = errors.New("user not found")
)

// User is one row of the users table.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    string
}

// Users reads and writes the users table.
type Users struct {
	db *sql.DB
}

func NewUsers(db *sql.DB) *Users { return &Users{db: db} }

// Create inserts a user. A duplicate username is detected by the UNIQUE
// constraint in the database (not by a check-then-insert, which could race).
func (u *Users) Create(ctx context.Context, username, passwordHash string) (User, error) {
	user := User{Username: username, PasswordHash: passwordHash}
	err := u.db.QueryRowContext(ctx,
		`INSERT INTO users (username, password_hash) VALUES (?, ?) RETURNING id, created_at`,
		username, passwordHash,
	).Scan(&user.ID, &user.CreatedAt)

	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return User{}, ErrUsernameTaken
	}
	if err != nil {
		return User{}, err
	}
	return user, nil
}

// GetByUsername returns ErrUserNotFound when no row matches.
func (u *Users) GetByUsername(ctx context.Context, username string) (User, error) {
	var user User
	err := u.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	return user, err
}
