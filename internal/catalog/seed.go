package catalog

// DemoSeed contains metadata only; MangaHub does not host manga pages or chapters.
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
		{
			ID: "bleach", Title: "Bleach", Author: "Tite Kubo",
			Genres: []string{"Action", "Adventure", "Supernatural"},
			Status: StatusCompleted, TotalChapters: 686,
			Description: "A student gains the power to protect people from supernatural threats.",
		},
		{
			ID: "demon-slayer", Title: "Demon Slayer", Author: "Koyoharu Gotouge",
			Genres: []string{"Action", "Adventure", "Historical"},
			Status: StatusCompleted, TotalChapters: 205,
			Description: "A young swordsman searches for a way to restore his sister's humanity.",
		},
		{
			ID: "my-hero-academia", Title: "My Hero Academia", Author: "Kohei Horikoshi",
			Genres: []string{"Action", "Adventure", "Superhero"},
			Status: StatusCompleted, TotalChapters: 430,
			Description: "An aspiring hero trains at a school for people with extraordinary abilities.",
		},
		{
			ID: "jujutsu-kaisen", Title: "Jujutsu Kaisen", Author: "Gege Akutami",
			Genres: []string{"Action", "Dark Fantasy", "Supernatural"},
			Status: StatusCompleted, TotalChapters: 271,
			Description: "Students confront dangerous curses while learning supernatural techniques.",
		},
		{
			ID: "chainsaw-man", Title: "Chainsaw Man", Author: "Tatsuki Fujimoto",
			Genres: []string{"Action", "Horror", "Supernatural"},
			Status: StatusOngoing, TotalChapters: 190,
			Description: "A young hunter navigates a dangerous world shaped by devils.",
		},
		{
			ID: "spy-x-family", Title: "Spy x Family", Author: "Tatsuya Endo",
			Genres: []string{"Action", "Comedy", "Slice of Life"},
			Status: StatusOngoing, TotalChapters: 115,
			Description: "A spy's cover family hides secrets of its own.",
		},
		{
			ID: "haikyu", Title: "Haikyu!!", Author: "Haruichi Furudate",
			Genres: []string{"Comedy", "Drama", "Sports"},
			Status: StatusCompleted, TotalChapters: 402,
			Description: "A determined volleyball player works to compete at the highest level.",
		},
		{
			ID: "blue-lock", Title: "Blue Lock", Author: "Muneyuki Kaneshiro",
			Genres: []string{"Drama", "Sports"},
			Status: StatusOngoing, TotalChapters: 300,
			Description: "A group of young strikers compete in an intense football program.",
		},
		{
			ID: "berserk", Title: "Berserk", Author: "Kentaro Miura",
			Genres: []string{"Action", "Dark Fantasy", "Drama"},
			Status: StatusHiatus, TotalChapters: 374,
			Description: "A solitary warrior struggles through a brutal medieval fantasy world.",
		},
		{
			ID: "hunter-x-hunter", Title: "Hunter x Hunter", Author: "Yoshihiro Togashi",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusHiatus, TotalChapters: 410,
			Description: "A boy sets out to find his father and becomes a licensed hunter.",
		},
		{
			ID: "vinland-saga", Title: "Vinland Saga", Author: "Makoto Yukimura",
			Genres: []string{"Action", "Adventure", "Historical"},
			Status: StatusCompleted, TotalChapters: 220,
			Description: "A young warrior seeks purpose amid conflict in the Viking era.",
		},
		{
			ID: "frieren", Title: "Frieren: Beyond Journey's End", Author: "Kanehito Yamada",
			Genres: []string{"Adventure", "Drama", "Fantasy"},
			Status: StatusOngoing, TotalChapters: 140,
			Description: "An elf mage reflects on time and friendship after an old adventure.",
		},
		{
			ID: "dr-stone", Title: "Dr. Stone", Author: "Riichiro Inagaki",
			Genres: []string{"Adventure", "Comedy", "Science Fiction"},
			Status: StatusCompleted, TotalChapters: 232,
			Description: "A science-minded student works to rebuild civilization after a global event.",
		},
		{
			ID: "black-clover", Title: "Black Clover", Author: "Yuki Tabata",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusOngoing, TotalChapters: 380,
			Description: "Two rivals pursue leadership in a kingdom where magic is common.",
		},
		{
			ID: "tokyo-revengers", Title: "Tokyo Revengers", Author: "Ken Wakui",
			Genres: []string{"Action", "Drama", "Time Travel"},
			Status: StatusCompleted, TotalChapters: 278,
			Description: "A young man tries to change the future by revisiting his past.",
		},
		{
			ID: "mob-psycho-100", Title: "Mob Psycho 100", Author: "ONE",
			Genres: []string{"Action", "Comedy", "Supernatural"},
			Status: StatusCompleted, TotalChapters: 101,
			Description: "A reserved student learns to balance psychic powers and everyday life.",
		},
		{
			ID: "one-punch-man", Title: "One-Punch Man", Author: "ONE",
			Genres: []string{"Action", "Comedy", "Superhero"},
			Status: StatusOngoing, TotalChapters: 215,
			Description: "An overwhelmingly strong hero searches for a satisfying challenge.",
		},
		{
			ID: "slam-dunk", Title: "Slam Dunk", Author: "Takehiko Inoue",
			Genres: []string{"Comedy", "Drama", "Sports"},
			Status: StatusCompleted, TotalChapters: 276,
			Description: "A high-school team grows together through competitive basketball.",
		},
		{
			ID: "death-note", Title: "Death Note", Author: "Tsugumi Ohba",
			Genres: []string{"Drama", "Mystery", "Supernatural"},
			Status: StatusCompleted, TotalChapters: 108,
			Description: "A student and a detective become locked in a battle of strategy.",
		},
		{
			ID: "fullmetal-alchemist", Title: "Fullmetal Alchemist", Author: "Hiromu Arakawa",
			Genres: []string{"Action", "Adventure", "Fantasy"},
			Status: StatusCompleted, TotalChapters: 108,
			Description: "Two siblings search for a way to undo the consequences of forbidden alchemy.",
		},
		{
			ID: "yotsuba", Title: "Yotsuba&!", Author: "Kiyohiko Azuma",
			Genres: []string{"Comedy", "Slice of Life"},
			Status: StatusOngoing, TotalChapters: 108,
			Description: "A curious child discovers the small wonders of everyday life.",
		},
		{
			ID: "nana", Title: "Nana", Author: "Ai Yazawa",
			Genres: []string{"Drama", "Romance", "Slice of Life"},
			Status: StatusHiatus, TotalChapters: 84,
			Description: "Two young women with the same name build separate lives in Tokyo.",
		},
		{
			ID: "vagabond", Title: "Vagabond", Author: "Takehiko Inoue",
			Genres: []string{"Action", "Drama", "Historical"},
			Status: StatusHiatus, TotalChapters: 327,
			Description: "A swordsman pursues mastery and understanding in feudal Japan.",
		},
		{
			ID: "kingdom", Title: "Kingdom", Author: "Yasuhisa Hara",
			Genres: []string{"Action", "Drama", "Historical"},
			Status: StatusOngoing, TotalChapters: 830,
			Description: "A young soldier rises through the ranks during China's unification.",
		},
		{
			ID: "dorohedoro", Title: "Dorohedoro", Author: "Q Hayashida",
			Genres: []string{"Action", "Comedy", "Dark Fantasy"},
			Status: StatusCompleted, TotalChapters: 167,
			Description: "An amnesiac and his friend search for answers in a strange city.",
		},
		{
			ID: "fire-force", Title: "Fire Force", Author: "Atsushi Ohkubo",
			Genres: []string{"Action", "Drama", "Supernatural"},
			Status: StatusCompleted, TotalChapters: 304,
			Description: "A special firefighting team investigates mysterious human combustion.",
		},
		{
			ID: "act-age", Title: "Act-Age", Author: "Tatsuya Matsuki",
			Genres: []string{"Drama", "Slice of Life"},
			Status: StatusCancelled, TotalChapters: 123,
			Description: "A young performer works to establish herself in the acting world.",
		},
	}
}
