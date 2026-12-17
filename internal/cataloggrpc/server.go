package cataloggrpc

import (
	"context"
	"errors"
	"log"

	catalogv1 "mangahub/gen/catalog/v1"
	"mangahub/internal/catalog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100
)

type Store interface {
	Search(ctx context.Context, query string, limit int) ([]catalog.Manga, error)
	Get(ctx context.Context, id string) (catalog.Manga, error)
	UpdateChapters(ctx context.Context, id string, total int32) (catalog.Manga, error)
}

type Server struct {
	catalogv1.UnimplementedMangaCatalogServer
	store Store
}

func NewServer(store Store) (*Server, error) {
	if store == nil {
		return nil, errors.New("catalog store is required")
	}
	return &Server{store: store}, nil
}

func (s *Server) SearchManga(ctx context.Context, req *catalogv1.SearchMangaRequest) (*catalogv1.SearchMangaResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	limit := req.GetLimit()
	if limit < 0 {
		return nil, status.Error(codes.InvalidArgument, "limit must not be negative")
	}
	if limit == 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}

	results, err := s.store.Search(ctx, req.GetQuery(), int(limit))
	if err != nil {
		return nil, toStatusError("SearchManga", err)
	}

	items := make([]*catalogv1.Manga, 0, len(results))
	for _, item := range results {
		pbItem, err := toProtoManga(item)
		if err != nil {
			log.Printf("cataloggrpc SearchManga: %v", err)
			return nil, status.Error(codes.Internal, "internal catalog error")
		}
		items = append(items, pbItem)
	}

	return &catalogv1.SearchMangaResponse{
		Items: items,
		Count: int32(len(items)),
	}, nil
}

func (s *Server) GetManga(ctx context.Context, req *catalogv1.GetMangaRequest) (*catalogv1.Manga, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	id := req.GetId()
	if !catalog.ValidMangaID(id) {
		return nil, status.Error(codes.InvalidArgument, "invalid manga id")
	}

	item, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, toStatusError("GetManga", err)
	}

	pbItem, err := toProtoManga(item)
	if err != nil {
		log.Printf("cataloggrpc GetManga: %v", err)
		return nil, status.Error(codes.Internal, "internal catalog error")
	}
	return pbItem, nil
}

func (s *Server) UpdateChapters(ctx context.Context, req *catalogv1.UpdateChaptersRequest) (*catalogv1.Manga, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	id := req.GetMangaId()
	if !catalog.ValidMangaID(id) {
		return nil, status.Error(codes.InvalidArgument, "invalid manga id")
	}

	total := req.GetTotalChapters()
	if total < 0 {
		return nil, status.Error(codes.InvalidArgument, "total_chapters must be non-negative")
	}

	item, err := s.store.UpdateChapters(ctx, id, total)
	if err != nil {
		return nil, toStatusError("UpdateChapters", err)
	}

	pbItem, err := toProtoManga(item)
	if err != nil {
		log.Printf("cataloggrpc UpdateChapters: %v", err)
		return nil, status.Error(codes.Internal, "internal catalog error")
	}
	return pbItem, nil
}

func toProtoManga(item catalog.Manga) (*catalogv1.Manga, error) {
	pbStatus, err := toProtoStatus(item.Status)
	if err != nil {
		return nil, err
	}

	genres := make([]string, len(item.Genres))
	copy(genres, item.Genres)

	return &catalogv1.Manga{
		Id:            item.ID,
		Title:         item.Title,
		Author:        item.Author,
		Genres:        genres,
		Status:        pbStatus,
		TotalChapters: item.TotalChapters,
		Description:   item.Description,
	}, nil
}

func toProtoStatus(s catalog.Status) (catalogv1.MangaStatus, error) {
	switch s {
	case catalog.StatusUnspecified:
		return catalogv1.MangaStatus_MANGA_STATUS_UNSPECIFIED, nil
	case catalog.StatusOngoing:
		return catalogv1.MangaStatus_MANGA_STATUS_ONGOING, nil
	case catalog.StatusCompleted:
		return catalogv1.MangaStatus_MANGA_STATUS_COMPLETED, nil
	case catalog.StatusHiatus:
		return catalogv1.MangaStatus_MANGA_STATUS_HIATUS, nil
	case catalog.StatusCancelled:
		return catalogv1.MangaStatus_MANGA_STATUS_CANCELLED, nil
	default:
		return catalogv1.MangaStatus_MANGA_STATUS_UNSPECIFIED, errors.New("unknown catalog status: " + string(s))
	}
}

func toStatusError(op string, err error) error {
	switch {
	case errors.Is(err, catalog.ErrInvalidID):
		return status.Error(codes.InvalidArgument, "invalid manga id")
	case errors.Is(err, catalog.ErrInvalidChapters):
		return status.Error(codes.InvalidArgument, "total_chapters must be non-negative and greater than current total")
	case errors.Is(err, catalog.ErrNotFound):
		return status.Error(codes.NotFound, "manga not found")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request timed out")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	default:
		log.Printf("cataloggrpc %s: %v", op, err)
		return status.Error(codes.Internal, "internal catalog error")
	}
}
