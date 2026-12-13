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
