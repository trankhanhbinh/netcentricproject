package catalogclient

import (
	"context"
	"errors"
	"time"

	catalogv1 "mangahub/gen/catalog/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const DefaultTimeout = 2 * time.Second

type Status string

const (
	StatusUnspecified Status = "UNSPECIFIED"
	StatusOngoing     Status = "ONGOING"
	StatusCompleted   Status = "COMPLETED"
	StatusHiatus      Status = "HIATUS"
	StatusCancelled   Status = "CANCELLED"
)

type Manga struct {
	ID            string
	Title         string
	Author        string
	Genres        []string
	Status        Status
	TotalChapters int32
	Description   string
}

type SearchResult struct {
	Items []Manga
	Count int32
}

type Option func(*Client)

type Client struct {
	conn    *grpc.ClientConn
	rpc     catalogv1.MangaCatalogClient
	timeout time.Duration
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.timeout = d
	}
}

func New(target string, opts ...Option) (*Client, error) {
	if target == "" {
		return nil, errors.New("catalog target address is required")
	}

	c := &Client{timeout: DefaultTimeout}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	if c.timeout <= 0 {
		return nil, errors.New("catalog timeout must be positive")
	}

	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	c.conn = conn
	c.rpc = catalogv1.NewMangaCatalogClient(conn)
	return c, nil
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) SearchManga(ctx context.Context, query string, limit int32) (SearchResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.rpc.SearchManga(callCtx, &catalogv1.SearchMangaRequest{Query: query, Limit: limit})
	if err != nil {
		return SearchResult{}, fromError(err)
	}

	pbItems := resp.GetItems()
	items := make([]Manga, 0, len(pbItems))
	for _, pbItem := range pbItems {
		items = append(items, fromProtoManga(pbItem))
	}
	return SearchResult{Items: items, Count: resp.GetCount()}, nil
}

func (c *Client) GetManga(ctx context.Context, id string) (Manga, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.rpc.GetManga(callCtx, &catalogv1.GetMangaRequest{Id: id})
	if err != nil {
		return Manga{}, fromError(err)
	}
	return fromProtoManga(resp), nil
}

func (c *Client) UpdateChapters(ctx context.Context, mangaID string, totalChapters int32) (Manga, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.rpc.UpdateChapters(callCtx, &catalogv1.UpdateChaptersRequest{
		MangaId: mangaID, TotalChapters: totalChapters,
	})
	if err != nil {
		return Manga{}, fromError(err)
	}
	return fromProtoManga(resp), nil
}

func fromProtoManga(m *catalogv1.Manga) Manga {
	if m == nil {
		return Manga{Genres: []string{}}
	}

	genres := make([]string, len(m.GetGenres()))
	copy(genres, m.GetGenres())

	return Manga{
		ID: m.GetId(), Title: m.GetTitle(), Author: m.GetAuthor(),
		Genres: genres, Status: fromProtoStatus(m.GetStatus()),
		TotalChapters: m.GetTotalChapters(), Description: m.GetDescription(),
	}
}

func fromProtoStatus(s catalogv1.MangaStatus) Status {
	switch s {
	case catalogv1.MangaStatus_MANGA_STATUS_ONGOING:
		return StatusOngoing
	case catalogv1.MangaStatus_MANGA_STATUS_COMPLETED:
		return StatusCompleted
	case catalogv1.MangaStatus_MANGA_STATUS_HIATUS:
		return StatusHiatus
	case catalogv1.MangaStatus_MANGA_STATUS_CANCELLED:
		return StatusCancelled
	default:
		return StatusUnspecified
	}
}
