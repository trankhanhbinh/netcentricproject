package library

import "context"

// StaticCatalog is a fixed, in-memory catalog used by cmd/backend until
// Person B's gRPC catalog service exists.
//
// TODO(A): replace with an adapter over B's catalog client (contract §1.3)
// and delete this file.
type StaticCatalog map[string]Manga

// NewStaticCatalog returns a few demo manga.
func NewStaticCatalog() StaticCatalog {
	return StaticCatalog{
		"one-piece":       {ID: "one-piece", Title: "One Piece", TotalChapters: 1100},
		"naruto":          {ID: "naruto", Title: "Naruto", TotalChapters: 700},
		"attack-on-titan": {ID: "attack-on-titan", Title: "Attack on Titan", TotalChapters: 139},
	}
}

func (c StaticCatalog) GetManga(_ context.Context, id string) (Manga, error) {
	m, ok := c[id]
	if !ok {
		return Manga{}, ErrMangaNotFound
	}
	return m, nil
}
