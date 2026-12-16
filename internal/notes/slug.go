package notes

import (
	"regexp"
	"strings"
)

const maxSlugLength = 40

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugify makes a slug out of any text. It may come out empty.
func slugify(text string) string {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if len(slug) > maxSlugLength {
		slug = strings.TrimRight(slug[:maxSlugLength], "-")
	}
	return slug
}
