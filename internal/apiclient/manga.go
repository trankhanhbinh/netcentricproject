package apiclient

import (
	"context"
	"net/http"
	"net/url"
)

type Manga struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Genres        []string `json:"genres"`
	Status        string   `json:"status"`
	TotalChapters int32    `json:"total_chapters"`
	Description   string   `json:"description"`
}

type MangaSearchResult struct {
	Items []Manga `json:"items"`
	Count int     `json:"count"`
}

type HealthStatus struct {
	Status  string `json:"status"`
	Catalog string `json:"catalog"`
}

func (c *Client) SearchManga(ctx context.Context, query string) (MangaSearchResult, error) {
	path := "/api/manga"
	if query != "" {
		values := url.Values{}
		values.Set("q", query)
		path += "?" + values.Encode()
	}

	var result MangaSearchResult
	err := c.do(ctx, http.MethodGet, path, nil, &result)
	return result, err
}

func (c *Client) GetManga(ctx context.Context, id string) (Manga, error) {
	var item Manga
	err := c.do(ctx, http.MethodGet, "/api/manga/"+url.PathEscape(id), nil, &item)
	return item, err
}

func (c *Client) Health(ctx context.Context) (HealthStatus, error) {
	var status HealthStatus
	err := c.do(ctx, http.MethodGet, "/api/health", nil, &status)
	return status, err
}
