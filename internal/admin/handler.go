// Package admin implements the F04 release trigger:
// POST /api/admin/manga/:id/release → catalog UpdateChapters → UDP alert.
package admin

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
	"mangahub/internal/library"
)

// ChapterUpdater changes a manga's chapter count in the catalog. Today the
// StaticCatalog implements it; later an adapter over B's gRPC UpdateChapters.
type ChapterUpdater interface {
	UpdateChapters(ctx context.Context, id string, total int) (library.Manga, error)
}

// Notifier announces a new chapter. The UDP server implements it; the
// return value is the number of datagrams sent (not delivered).
type Notifier interface {
	NotifyNewChapter(mangaID, title string, chapter int) int
}

type Handler struct {
	catalog ChapterUpdater
	notify  Notifier
}

func NewHandler(c ChapterUpdater, n Notifier) *Handler {
	return &Handler{catalog: c, notify: n}
}

// Routes must be registered on a group that already runs auth.RequireAuth;
// RequireAdmin is added here so a normal user gets 403.
func (h *Handler) Routes(rg *gin.RouterGroup) {
	rg.POST("/admin/manga/:id/release", auth.RequireAdmin(), h.release)
}

type releaseRequest struct {
	Chapter *int `json:"chapter"` // the new total chapter count
}

func (h *Handler) release(c *gin.Context) {
	id := c.Param("id")
	if !library.ValidMangaID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid manga id"})
		return
	}
	var req releaseRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Chapter == nil || *req.Chapter < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": `body must be {"chapter": <new total, >= 1>}`})
		return
	}

	// 1. Update the source of truth first.
	m, err := h.catalog.UpdateChapters(c.Request.Context(), id, *req.Chapter)
	switch {
	case errors.Is(err, library.ErrMangaNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "unknown manga"})
		return
	case errors.Is(err, library.ErrInvalidChapters):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	case errors.Is(err, library.ErrCatalogUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "catalog unavailable"})
		return
	case err != nil:
		log.Printf("admin: release: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// 2. Only after the update succeeded: announce it over UDP.
	sent := 0
	if h.notify != nil {
		sent = h.notify.NotifyNewChapter(m.ID, m.Title, m.TotalChapters)
	}

	c.JSON(http.StatusOK, gin.H{
		"manga_id":       m.ID,
		"title":          m.Title,
		"total_chapters": m.TotalChapters,
		"notified":       sent, // datagrams sent; UDP gives no delivery guarantee
	})
}
