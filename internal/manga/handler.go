package manga

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"mangahub/internal/catalogclient"

	"github.com/gin-gonic/gin"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100

	errCodeInvalidMangaID     = "invalid_manga_id"
	errCodeInvalidLimit       = "invalid_limit"
	errCodeInvalidRequest     = "invalid_request"
	errCodeMangaNotFound      = "manga_not_found"
	errCodeCatalogUnavailable = "catalog_unavailable"
	errCodeCatalogTimeout     = "catalog_timeout"
	errCodeInternal           = "internal_error"
)

var mangaIDPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

type Catalog interface {
	SearchManga(ctx context.Context, query string, limit int32) (catalogclient.SearchResult, error)
	GetManga(ctx context.Context, id string) (catalogclient.Manga, error)
}

type Handler struct {
	catalog Catalog
}

type mangaResponse struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Genres        []string `json:"genres"`
	Status        string   `json:"status"`
	TotalChapters int32    `json:"total_chapters"`
	Description   string   `json:"description"`
}

type searchResponse struct {
	Items []mangaResponse `json:"items"`
	Count int             `json:"count"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewHandler(catalog Catalog) (*Handler, error) {
	if catalog == nil {
		return nil, errors.New("manga catalog client is required")
	}
	return &Handler{catalog: catalog}, nil
}

func (h *Handler) Routes(rg *gin.RouterGroup) {
	rg.GET("/manga", h.Search)
	rg.GET("/manga/:id", h.Get)
}

func (h *Handler) Search(c *gin.Context) {
	limit, ok := parseLimit(c.Query("limit"))
	if !ok {
		c.JSON(http.StatusBadRequest, errorResponse{Error: errCodeInvalidLimit})
		return
	}

	result, err := h.catalog.SearchManga(c.Request.Context(), c.Query("q"), limit)
	if err != nil {
		writeCatalogError(c, "SearchManga", err)
		return
	}

	items := make([]mangaResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, toMangaResponse(item))
	}

	c.JSON(http.StatusOK, searchResponse{Items: items, Count: len(items)})
}

func (h *Handler) Get(c *gin.Context) {
	id := c.Param("id")
	if !mangaIDPattern.MatchString(id) {
		c.JSON(http.StatusBadRequest, errorResponse{Error: errCodeInvalidMangaID})
		return
	}

	item, err := h.catalog.GetManga(c.Request.Context(), id)
	if err != nil {
		writeCatalogError(c, "GetManga", err)
		return
	}

	c.JSON(http.StatusOK, toMangaResponse(item))
}

func parseLimit(raw string) (int32, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultSearchLimit, true
	}

	limit, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || limit < 0 {
		return 0, false
	}
	if limit == 0 {
		return defaultSearchLimit, true
	}
	if limit > maxSearchLimit {
		return maxSearchLimit, true
	}
	return int32(limit), true
}

func toMangaResponse(item catalogclient.Manga) mangaResponse {
	genres := make([]string, len(item.Genres))
	copy(genres, item.Genres)

	return mangaResponse{
		ID:            item.ID,
		Title:         item.Title,
		Author:        item.Author,
		Genres:        genres,
		Status:        string(item.Status),
		TotalChapters: item.TotalChapters,
		Description:   item.Description,
	}
}

func writeCatalogError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, catalogclient.ErrInvalidArgument):
		c.JSON(http.StatusBadRequest, errorResponse{Error: errCodeInvalidRequest})
	case errors.Is(err, catalogclient.ErrNotFound):
		c.JSON(http.StatusNotFound, errorResponse{Error: errCodeMangaNotFound})
	case errors.Is(err, catalogclient.ErrUnavailable):
		c.JSON(http.StatusServiceUnavailable, errorResponse{Error: errCodeCatalogUnavailable})
	case errors.Is(err, catalogclient.ErrDeadlineExceeded):
		c.JSON(http.StatusServiceUnavailable, errorResponse{Error: errCodeCatalogTimeout})
	default:
		log.Printf("manga handler %s: %v", op, err)
		c.JSON(http.StatusInternalServerError, errorResponse{Error: errCodeInternal})
	}
}
