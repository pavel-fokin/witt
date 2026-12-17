package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const tagPattern = `[\p{L}\p{N}][\p{L}\p{M}\p{N}-]*`

var validTag = regexp.MustCompile(`^` + tagPattern + `$`)

// ParseTags reads a comma-separated list of tags to search for: lowercase,
// valid and without repeats.
func ParseTags(list string) ([]string, error) {
	var tags []string
	for tag := range strings.SplitSeq(list, ",") {
		clean := strings.ToLower(strings.TrimSpace(tag))
		if clean == "" || slices.Contains(tags, clean) {
			continue
		}
		if !validTag.MatchString(clean) {
			return nil, Errorf(Invalid, "bad tag %q: use letters, digits and -, not starting with -", clean)
		}
		tags = append(tags, clean)
	}
	return tags, nil
}

// hashtag matches a tag in a text, with the # in the first group and the tag
// in the second. It comes after a space or a bracket, or the markup of bold text
// or a link. web/src/tags.ts colors the same tags.
var hashtag = regexp.MustCompile(`(?m)(?:^|[\s([*_~])(#)(` + tagPattern + `)`)

// findTags returns the tags written in a markdown text as #tag: lowercase,
// without repeats, in the order of the text. A tag has a letter, so #123 is
// none. Neither is what markdown does not show as text, such as the address of
// a link, nor what is in code.
func findTags(content string) []string {
	matches := hashtag.FindAllStringSubmatchIndex(content, -1)
	if matches == nil {
		return nil
	}
	shown := shownText([]byte(content))
	var tags []string
	for _, match := range matches {
		hash, tag, rest := match[2], strings.ToLower(content[match[4]:match[5]]), content[match[5]:]
		if strings.HasPrefix(rest, "_") || !strings.ContainsFunc(tag, unicode.IsLetter) || slices.Contains(tags, tag) {
			continue
		}
		if slices.ContainsFunc(shown, func(s text.Segment) bool { return s.Start <= hash && hash < s.Stop }) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// shownText returns where a markdown text has words to read, not code or markup.
func shownText(source []byte) []text.Segment {
	var shown []text.Segment
	// The walker returns no error of its own.
	_ = ast.Walk(goldmark.DefaultParser().Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if node.Kind() == ast.KindCodeSpan {
			return ast.WalkSkipChildren, nil
		}
		if words, ok := node.(*ast.Text); ok && entering {
			shown = append(shown, words.Segment)
		}
		return ast.WalkContinue, nil
	})
	return shown
}
