package library

import (
	"context"
	"errors"
)

// Manga is the catalog data the library needs: a title to show and the
// total chapter count to validate progress against.
type Manga struct {
	ID            string
	Title         string
	TotalChapters int
}

// Catalog is what the library needs from the manga catalog. It is defined
// here, by the consumer, so the library can be tested with a fake and does
// not depend on the gRPC package. catalogadapter.Adapter implements it over
// Bình's gRPC client, mapping gRPC NotFound → ErrMangaNotFound and
// Unavailable/DeadlineExceeded → ErrCatalogUnavailable (contract §1.4).
type Catalog interface {
	GetManga(ctx context.Context, id string) (Manga, error)
}

var (
	ErrMangaNotFound      = errors.New("manga not found")
	ErrCatalogUnavailable = errors.New("catalog unavailable")

	// ErrInvalidChapters: a release must raise total_chapters (gRPC
	// InvalidArgument in contract §1.2).
	ErrInvalidChapters = errors.New("new total must be greater than the current total")
)

// ValidMangaID reports whether id has the slug format of contract §1.1.
func ValidMangaID(id string) bool { return mangaIDRe.MatchString(id) }
