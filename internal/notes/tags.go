package notes

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var validTag = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ParseTags reads a comma-separated list of tags: lowercase, valid and without repeats.
func ParseTags(list string) ([]string, error) {
	var tags []string
	for tag := range strings.SplitSeq(list, ",") {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || slices.Contains(tags, tag) {
			continue
		}
		if !validTag.MatchString(tag) {
			return nil, fmt.Errorf("bad tag %q: use a-z, 0-9 and -, not starting with -", tag)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}
