// Package catalogadapter connects Person A's packages (library, admin,
// health) to Person B's gRPC catalog client. It only translates types and
// errors; the gRPC call, its 2 s deadline and the status-code decoding stay
// in internal/catalogclient.
package catalogadapter

import (
	"context"
	"errors"
	"fmt"
	"math"

	"mangahub/internal/catalogclient"
	"mangahub/internal/library"
)

// Remote is the part of *catalogclient.Client the adapter uses. An
// interface so tests can use a fake as well as a real gRPC server.
type Remote interface {
	GetManga(ctx context.Context, id string) (catalogclient.Manga, error)
	UpdateChapters(ctx context.Context, id string, total int32) (catalogclient.Manga, error)
	SearchManga(ctx context.Context, query string, limit int32) (catalogclient.SearchResult, error)
}

// Adapter implements library.Catalog, admin.ChapterUpdater and health.Pinger.
type Adapter struct {
	remote Remote
}

func New(r Remote) *Adapter { return &Adapter{remote: r} }

func (a *Adapter) GetManga(ctx context.Context, id string) (library.Manga, error) {
	m, err := a.remote.GetManga(ctx, id)
	if err != nil {
		return library.Manga{}, mapError(err)
	}
	return toLibrary(m), nil
}

func (a *Adapter) UpdateChapters(ctx context.Context, id string, total int) (library.Manga, error) {
	if total < 0 || total > math.MaxInt32 { // proto field is int32
		return library.Manga{}, library.ErrInvalidChapters
	}
	m, err := a.remote.UpdateChapters(ctx, id, int32(total))
	if err != nil {
		return library.Manga{}, mapError(err)
	}
	return toLibrary(m), nil
}

// Ping reports whether the catalog service answers. Any gRPC answer, even an
// error status, means it is up; only Unavailable/DeadlineExceeded mean down.
func (a *Adapter) Ping(ctx context.Context) error {
	_, err := a.remote.SearchManga(ctx, "", 1)
	if err != nil {
		if mapped := mapError(err); errors.Is(mapped, library.ErrCatalogUnavailable) {
			return mapped
		}
	}
	return nil
}

func toLibrary(m catalogclient.Manga) library.Manga {
	return library.Manga{ID: m.ID, Title: m.Title, TotalChapters: int(m.TotalChapters)}
}

// mapError turns catalogclient errors (contract §1.4) into the library
// errors that the handlers already map to HTTP status codes. The original
// error is kept with %v for the server log.
func mapError(err error) error {
	switch {
	case errors.Is(err, catalogclient.ErrNotFound):
		return fmt.Errorf("%w: %v", library.ErrMangaNotFound, err)
	case errors.Is(err, catalogclient.ErrUnavailable),
		errors.Is(err, catalogclient.ErrDeadlineExceeded):
		return fmt.Errorf("%w: %v", library.ErrCatalogUnavailable, err)
	case errors.Is(err, catalogclient.ErrInvalidArgument):
		// The catalog's only InvalidArgument we can trigger after our own
		// slug check is "new total not greater than current" (§1.2).
		return fmt.Errorf("%w: %v", library.ErrInvalidChapters, err)
	default:
		return err // → 500 in the handlers
	}
}
