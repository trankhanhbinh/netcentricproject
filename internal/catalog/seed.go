package catalog

// DemoSeed is a small local dataset for the course demonstration.
// It contains metadata only; MangaHub does not host manga pages or chapters.
func DemoSeed() []Manga {
	return []Manga{
		{
			ID: "one-piece", Title: "One Piece", Author: "Eiichiro Oda",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusOngoing, TotalChapters: 1100,
			Description: "A pirate adventure about Monkey D. Luffy and his crew searching for the legendary One Piece.",
		},
		{
			ID: "naruto", Title: "Naruto", Author: "Masashi Kishimoto",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusCompleted, TotalChapters: 700,
			Description: "A young ninja seeks recognition and dreams of becoming the leader of his village.",
		},
		{
			ID: "attack-on-titan", Title: "Attack on Titan", Author: "Hajime Isayama",
			Genres: []string{"Action", "Drama", "Dark Fantasy"},
			Status: StatusCompleted, TotalChapters: 139,
			Description: "Humanity fights for survival behind enormous walls while facing mysterious Titans.",
		},
	}
}
