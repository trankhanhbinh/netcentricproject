package library

import (
	"context"
	"sync"
)

// StaticCatalog is a fixed, in-memory catalog used by cmd/backend until
// Person B's gRPC catalog service exists. It also supports UpdateChapters
// so the admin release (F04) can be demonstrated before then.
//
// TODO(A): replace with an adapter over B's catalog client (contract §1.3)
// and delete this file.
type StaticCatalog struct {
	// mu guards manga: HTTP handlers run concurrently, and a release
	// writes while library requests read.
	mu    sync.RWMutex
	manga map[string]Manga
}

// NewStaticCatalog returns a few demo manga.
func NewStaticCatalog() *StaticCatalog {
	return &StaticCatalog{manga: map[string]Manga{
		"one-piece":       {ID: "one-piece", Title: "One Piece", TotalChapters: 1100},
		"naruto":          {ID: "naruto", Title: "Naruto", TotalChapters: 700},
		"attack-on-titan": {ID: "attack-on-titan", Title: "Attack on Titan", TotalChapters: 139},
	}}
}

func (c *StaticCatalog) GetManga(_ context.Context, id string) (Manga, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m, ok := c.manga[id]
	if !ok {
		return Manga{}, ErrMangaNotFound
	}
	return m, nil
}

// UpdateChapters sets a new, higher total chapter count.
func (c *StaticCatalog) UpdateChapters(_ context.Context, id string, total int) (Manga, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.manga[id]
	if !ok {
		return Manga{}, ErrMangaNotFound
	}
	if total <= m.TotalChapters {
		return Manga{}, ErrInvalidChapters
	}
	m.TotalChapters = total
	c.manga[id] = m
	return m, nil
}
