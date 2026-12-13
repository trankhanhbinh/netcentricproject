package library

import (
	"context"
	"errors"
	"testing"
)

func TestStaticCatalog(t *testing.T) {
	var cat Catalog = NewStaticCatalog() // also checks it implements Catalog

	m, err := cat.GetManga(context.Background(), "one-piece")
	if err != nil || m.TotalChapters == 0 || m.Title == "" {
		t.Fatalf("one-piece = %+v, %v", m, err)
	}
	if _, err := cat.GetManga(context.Background(), "no-such-manga"); !errors.Is(err, ErrMangaNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrMangaNotFound", err)
	}
}

func TestStaticCatalogUpdateChapters(t *testing.T) {
	cat := NewStaticCatalog()
	ctx := context.Background()

	m, err := cat.UpdateChapters(ctx, "attack-on-titan", 140)
	if err != nil || m.TotalChapters != 140 {
		t.Fatalf("raise to 140 = %+v, %v", m, err)
	}
	if got, _ := cat.GetManga(ctx, "attack-on-titan"); got.TotalChapters != 140 {
		t.Fatalf("GetManga after update = %d, want 140", got.TotalChapters)
	}
	if _, err := cat.UpdateChapters(ctx, "attack-on-titan", 140); !errors.Is(err, ErrInvalidChapters) {
		t.Fatalf("same total: err = %v, want ErrInvalidChapters", err)
	}
	if _, err := cat.UpdateChapters(ctx, "no-such-manga", 5); !errors.Is(err, ErrMangaNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrMangaNotFound", err)
	}
}
