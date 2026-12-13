package library

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"

	"mangahub/internal/auth"
)

// mangaIDRe is the slug format agreed in contract §1.1, e.g. "one-piece".
var mangaIDRe = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// SessionHeader lets the TUI say which TCP session it owns, so the progress
// push skips that session (contract §5.1).
const SessionHeader = "X-Session-ID"

// Handler serves the library endpoints. Routes must be registered on a
// group that already runs auth.RequireAuth.
type Handler struct {
	lib     *Library
	catalog Catalog
	notify  Notifier
}

func NewHandler(lib *Library, cat Catalog, n Notifier) *Handler {
	return &Handler{lib: lib, catalog: cat, notify: n}
}

// Routes registers GET/POST /library and PUT /library/:mangaId/progress.
func (h *Handler) Routes(rg *gin.RouterGroup) {
	rg.GET("/library", h.list)
	rg.POST("/library", h.add)
	rg.PUT("/library/:mangaId/progress", h.updateProgress)
}

func (h *Handler) list(c *gin.Context) {
	user := auth.CurrentUser(c)
	entries, err := h.lib.List(c.Request.Context(), user.UserID)
	if err != nil {
		internalError(c, "list", err)
		return
	}
	// One catalog call per row (contract §1.5). If the catalog is down the
	// list is still returned, just without titles.
	for i := range entries {
		h.fillFromCatalog(c.Request.Context(), &entries[i])
	}
	c.JSON(http.StatusOK, entries)
}

type addRequest struct {
	MangaID string `json:"manga_id"`
	Status  string `json:"status"`
}

func (h *Handler) add(c *gin.Context) {
	var req addRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if !mangaIDRe.MatchString(req.MangaID) {
		badRequest(c, "manga_id must be a lowercase slug like one-piece")
		return
	}
	if req.Status == "" {
		req.Status = StatusPlanToRead
	}
	if !ValidStatus(req.Status) {
		badRequest(c, "status must be plan-to-read, reading or completed")
		return
	}

	// Ask the catalog first so an unknown manga is 404, not a stored row.
	manga, err := h.catalog.GetManga(c.Request.Context(), req.MangaID)
	if err != nil {
		catalogError(c, err)
		return
	}

	user := auth.CurrentUser(c)
	e, err := h.lib.Add(c.Request.Context(), user.UserID, req.MangaID, req.Status)
	if errors.Is(err, ErrAlreadyInLibrary) {
		c.JSON(http.StatusConflict, gin.H{"error": "manga already in library"})
		return
	}
	if err != nil {
		internalError(c, "add", err)
		return
	}
	e.Title, e.TotalChapters = manga.Title, manga.TotalChapters
	c.JSON(http.StatusCreated, e)
}

// progressRequest uses pointers so "field not sent" (nil) is different from
// "set chapter to 0".
type progressRequest struct {
	CurrentChapter *int    `json:"current_chapter"`
	Status         *string `json:"status"`
}

func (h *Handler) updateProgress(c *gin.Context) {
	mangaID := c.Param("mangaId")
	if !mangaIDRe.MatchString(mangaID) {
		badRequest(c, "invalid manga id")
		return
	}

	var req progressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.CurrentChapter == nil && req.Status == nil {
		badRequest(c, "send current_chapter and/or status")
		return
	}
	if req.Status != nil && !ValidStatus(*req.Status) {
		badRequest(c, "status must be plan-to-read, reading or completed")
		return
	}

	ctx := c.Request.Context()
	var manga Manga
	if req.CurrentChapter != nil {
		// The upper bound comes from the catalog, never from the client.
		var err error
		manga, err = h.catalog.GetManga(ctx, mangaID)
		if err != nil {
			catalogError(c, err)
			return
		}
		if ch := *req.CurrentChapter; ch < 0 || ch > manga.TotalChapters {
			badRequest(c, "current_chapter must be between 0 and total_chapters")
			return
		}
	}

	user := auth.CurrentUser(c)
	e, err := h.lib.UpdateProgress(ctx, user.UserID, mangaID, req.CurrentChapter, req.Status)
	if errors.Is(err, ErrNotInLibrary) {
		c.JSON(http.StatusNotFound, gin.H{"error": "manga not in library"})
		return
	}
	if err != nil {
		internalError(c, "update progress", err)
		return
	}

	if manga.ID != "" {
		e.Title, e.TotalChapters = manga.Title, manga.TotalChapters
	} else {
		h.fillFromCatalog(ctx, &e)
	}

	// Only after the database update succeeded: tell the user's other
	// TCP sessions. The header is just a hint about which session to skip;
	// the user id still comes from the JWT.
	if h.notify != nil {
		h.notify.PublishProgress(user.UserID, c.GetHeader(SessionHeader), e)
	}
	c.JSON(http.StatusOK, e)
}

// fillFromCatalog adds title and total chapters to e, best effort.
func (h *Handler) fillFromCatalog(ctx context.Context, e *Entry) {
	m, err := h.catalog.GetManga(ctx, e.MangaID)
	if err != nil {
		return
	}
	e.Title, e.TotalChapters = m.Title, m.TotalChapters
}

// catalogError maps catalog errors to the status codes in CLAUDE.md.
func catalogError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrMangaNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "unknown manga"})
	case errors.Is(err, ErrCatalogUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "catalog unavailable"})
	default:
		internalError(c, "catalog", err)
	}
}

func badRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": msg})
}

func internalError(c *gin.Context, op string, err error) {
	log.Printf("library: %s: %v", op, err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}
