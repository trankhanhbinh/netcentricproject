package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"mangahub/internal/store"
)

// TestUserSurvivesRestart simulates a backend restart: write a user, close
// the database file, open it again and read the user back.
func TestUserSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "backend.db")
	ctx := context.Background()

	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := HashPassword("secret1")
	if _, err := NewUsers(db).Create(ctx, "alice", hash); err != nil {
		t.Fatal(err)
	}
	db.Close()

	db, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	u, err := NewUsers(db).GetByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("after reopen: %v", err)
	}
	if !CheckPassword(u.PasswordHash, "secret1") {
		t.Fatal("stored hash does not match the original password")
	}
	if u.PasswordHash == "secret1" {
		t.Fatal("password stored in plain text")
	}
}

func TestCreateDuplicate(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := NewUsers(db)

	users.Create(context.Background(), "alice", "h1")
	if _, err := users.Create(context.Background(), "alice", "h2"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("got %v, want ErrUsernameTaken", err)
	}
	if _, err := users.GetByUsername(context.Background(), "bob"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("got %v, want ErrUserNotFound", err)
	}
}
