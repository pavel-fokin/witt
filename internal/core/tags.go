package core

import (
	"regexp"
	"slices"
	"strings"
)

var validTag = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ParseTags reads a comma-separated list of tags: lowercase, valid and without repeats.
func ParseTags(list string) ([]string, error) {
	return TagList(strings.Split(list, ","))
}

// TagList checks tags that are already separate, with the rules of ParseTags. A
// tag with a comma in it is bad, not two tags.
func TagList(list []string) ([]string, error) {
	var tags []string
	for _, tag := range list {
		clean := strings.ToLower(strings.TrimSpace(tag))
		if clean == "" || slices.Contains(tags, clean) {
			continue
		}
		if !validTag.MatchString(clean) {
			return nil, Errorf(Invalid, "bad tag %q: use a-z, 0-9 and -, not starting with -", clean)
		}
		tags = append(tags, clean)
	}
	return tags, nil
}
