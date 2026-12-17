package catalog

import "regexp"

var mangaIDPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// ValidMangaID reports whether id follows the shared Manga ID contract.
func ValidMangaID(id string) bool {
	return mangaIDPattern.MatchString(id)
}
