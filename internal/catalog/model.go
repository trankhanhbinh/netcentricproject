package catalog

// Status is the publication state of a manga.
type Status string

const (
	StatusUnspecified Status = "UNSPECIFIED"
	StatusOngoing     Status = "ONGOING"
	StatusCompleted   Status = "COMPLETED"
	StatusHiatus      Status = "HIATUS"
	StatusCancelled   Status = "CANCELLED"
)

// Manga is the catalog record shared by the repository and gRPC layer.
type Manga struct {
	ID            string
	Title         string
	Author        string
	Genres        []string
	Status        Status
	TotalChapters int32
	Description   string
}
