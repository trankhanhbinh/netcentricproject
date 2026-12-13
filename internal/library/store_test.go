package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"mangahub/internal/auth"
	"mangahub/internal/store"
)

// newTestDB opens a fresh in-memory database.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// newUser inserts a user (user_library has a foreign key to users) and returns its id.
func newUser(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()
	u, err := auth.NewUsers(db).Create(context.Background(), name, "hash")
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func ptr[T any](v T) *T { return &v }

func TestAddAndList(t *testing.T) {
	db := newTestDB(t)
	lib := New(db)
	ctx := context.Background()
	alice := newUser(t, db, "alice")

	e, err := lib.Add(ctx, alice, "one-piece", StatusReading)
	if err != nil {
		t.Fatal(err)
	}
	if e.CurrentChapter != 0 || e.Version != 1 || e.Status != StatusReading {
		t.Fatalf("new entry = %+v, want chapter 0, version 1, reading", e)
	}

	_, err = lib.Add(ctx, alice, "one-piece", StatusReading)
	if !errors.Is(err, ErrAlreadyInLibrary) {
		t.Fatalf("duplicate add: err = %v, want ErrAlreadyInLibrary", err)
	}

	list, err := lib.List(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].MangaID != "one-piece" {
		t.Fatalf("list = %+v, want one entry one-piece", list)
	}
}

func TestListEmptyIsNotNil(t *testing.T) {
	db := newTestDB(t)
	list, err := New(db).List(context.Background(), newUser(t, db, "alice"))
	if err != nil {
		t.Fatal(err)
	}
	if list == nil {
		t.Fatal("empty list is nil, want [] so the JSON is an array")
	}
}

func TestUpdateProgressIncrementsVersion(t *testing.T) {
	db := newTestDB(t)
	lib := New(db)
	ctx := context.Background()
	alice := newUser(t, db, "alice")
	if _, err := lib.Add(ctx, alice, "one-piece", StatusPlanToRead); err != nil {
		t.Fatal(err)
	}

	e, err := lib.UpdateProgress(ctx, alice, "one-piece", ptr(5), ptr(StatusReading))
	if err != nil {
		t.Fatal(err)
	}
	if e.CurrentChapter != 5 || e.Status != StatusReading || e.Version != 2 {
		t.Fatalf("after 1st update = %+v, want chapter 5, reading, version 2", e)
	}

	// Only the status: the chapter must stay 5.
	e, err = lib.UpdateProgress(ctx, alice, "one-piece", nil, ptr(StatusCompleted))
	if err != nil {
		t.Fatal(err)
	}
	if e.CurrentChapter != 5 || e.Status != StatusCompleted || e.Version != 3 {
		t.Fatalf("after 2nd update = %+v, want chapter 5, completed, version 3", e)
	}
}

func TestUpdateProgressOtherUsersRow(t *testing.T) {
	db := newTestDB(t)
	lib := New(db)
	ctx := context.Background()
	alice := newUser(t, db, "alice")
	bob := newUser(t, db, "bob")
	if _, err := lib.Add(ctx, alice, "one-piece", StatusReading); err != nil {
		t.Fatal(err)
	}

	_, err := lib.UpdateProgress(ctx, bob, "one-piece", ptr(10), nil)
	if !errors.Is(err, ErrNotInLibrary) {
		t.Fatalf("bob updating alice's entry: err = %v, want ErrNotInLibrary", err)
	}

	list, _ := lib.List(ctx, alice)
	if list[0].CurrentChapter != 0 || list[0].Version != 1 {
		t.Fatalf("alice's entry changed: %+v", list[0])
	}
}
