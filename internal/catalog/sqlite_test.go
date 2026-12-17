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
	if err := repo.Seed(context.Background(), smallTestSeed()); err != nil {
		t.Fatal(err)
	}
	return repo
}

func smallTestSeed() []Manga {
	return []Manga{
		{
			ID: "one-piece", Title: "One Piece", Author: "Eiichiro Oda",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusOngoing, TotalChapters: 1100,
			Description: "A pirate adventure about a crew searching for a legendary treasure.",
		},
		{
			ID: "naruto", Title: "Naruto", Author: "Masashi Kishimoto",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusCompleted, TotalChapters: 700,
			Description: "A young ninja dreams of becoming the leader of his village.",
		},
		{
			ID: "attack-on-titan", Title: "Attack on Titan", Author: "Hajime Isayama",
			Genres: []string{"Action", "Drama", "Dark Fantasy"},
			Status: StatusCompleted, TotalChapters: 139,
			Description: "Humanity fights for survival behind enormous walls.",
		},
	}
}

func TestDemoSeedHasThirtyItemsAndAllPublicationStatuses(t *testing.T) {
	seed := DemoSeed()
	if len(seed) != 30 {
		t.Fatalf("DemoSeed() returned %d items, want 30", len(seed))
	}

	wantStatuses := map[Status]bool{
		StatusOngoing:   false,
		StatusCompleted: false,
		StatusHiatus:    false,
		StatusCancelled: false,
	}
	seenIDs := make(map[string]bool, len(seed))
	for _, manga := range seed {
		if seenIDs[manga.ID] {
			t.Errorf("duplicate manga ID %q", manga.ID)
		}
		seenIDs[manga.ID] = true
		if _, ok := wantStatuses[manga.Status]; ok {
			wantStatuses[manga.Status] = true
		}
	}
	for status, found := range wantStatuses {
		if !found {
			t.Errorf("DemoSeed() does not include status %q", status)
		}
	}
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
	if err := repo.Seed(context.Background(), smallTestSeed()); err != nil {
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
