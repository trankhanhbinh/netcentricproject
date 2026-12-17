package catalog

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTestRepository(t *testing.T) *Repository {
	t.Helper()
	repo, err := Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := repo.Seed(context.Background(), DemoSeed()); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestValidMangaID(t *testing.T) {
	for _, id := range []string{"one-piece", "a", "a-1"} {
		if !ValidMangaID(id) {
			t.Errorf("ValidMangaID(%q) = false", id)
		}
	}
	for _, id := range []string{"", "One-Piece", "one_piece", "a/b", "a" + string(make([]byte, 65))} {
		if ValidMangaID(id) {
			t.Errorf("ValidMangaID(%q) = true", id)
		}
	}
}

func TestSearchByTitleAndAuthor(t *testing.T) {
	repo := openTestRepository(t)
	ctx := context.Background()

	got, err := repo.Search(ctx, "piece", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "one-piece" {
		t.Fatalf("Search(title) = %#v, want One Piece", got)
	}

	got, err = repo.Search(ctx, "kishimoto", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "naruto" {
		t.Fatalf("Search(author) = %#v, want Naruto", got)
	}
}

func TestSearchEmptyAndLimit(t *testing.T) {
	repo := openTestRepository(t)
	ctx := context.Background()

	got, err := repo.Search(ctx, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("Search(empty) returned %d items, want 3", len(got))
	}
	got, err = repo.Search(ctx, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Attack on Titan" {
		t.Fatalf("Search(limit=1) = %#v", got)
	}
}

func TestGetInvalidAndMissing(t *testing.T) {
	repo := openTestRepository(t)
	ctx := context.Background()

	if _, err := repo.Get(ctx, "One Piece"); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("Get(malformed) error = %v, want ErrInvalidID", err)
	}
	if _, err := repo.Get(ctx, "missing-manga"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateChaptersAbsoluteAndValidation(t *testing.T) {
	repo := openTestRepository(t)
	ctx := context.Background()

	got, err := repo.UpdateChapters(ctx, "naruto", 701)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalChapters != 701 {
		t.Fatalf("updated total = %d, want 701", got.TotalChapters)
	}
	if _, err := repo.UpdateChapters(ctx, "naruto", 701); !errors.Is(err, ErrInvalidChapters) {
		t.Fatalf("same total error = %v, want ErrInvalidChapters", err)
	}
	if _, err := repo.UpdateChapters(ctx, "naruto", -1); !errors.Is(err, ErrInvalidChapters) {
		t.Fatalf("negative total error = %v, want ErrInvalidChapters", err)
	}
	if _, err := repo.UpdateChapters(ctx, "unknown", 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing manga error = %v, want ErrNotFound", err)
	}
}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	repo, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Seed(context.Background(), DemoSeed()); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateChapters(context.Background(), "naruto", 701); err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get(context.Background(), "naruto")
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalChapters != 701 {
		t.Fatalf("persisted total = %d, want 701", got.TotalChapters)
	}
}
