package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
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

// hashtag matches a tag in a text that is shown. It comes after a space or a
// bracket. web/src/tags.ts colors the same tags.
var hashtag = regexp.MustCompile(`(?:^|[\s\p{Z}([])#(` + tagPattern + `)`)

// wordGoesOn matches what follows a tag that is only a part of a word, as in #a_b.
var wordGoesOn = regexp.MustCompile(`^_+[\p{L}\p{N}]`)

// FindTags returns the tags written in a markdown text as #tag: lowercase,
// without repeats, in the order of the text. A tag has a letter, so #123 is
// none.
func FindTags(content string) []string {
	if !strings.Contains(content, "#") {
		return nil
	}
	var tags []string
	for _, shown := range shownTexts([]byte(content)) {
		for _, match := range hashtag.FindAllStringSubmatchIndex(shown, -1) {
			tag, rest := strings.ToLower(shown[match[2]:match[3]]), shown[match[3]:]
			if strings.ContainsFunc(tag, unicode.IsLetter) && !wordGoesOn.MatchString(rest) && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// markdown reads what the page does: GitHub's markdown, with footnotes.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote)).Parser()

// shownTexts returns the pieces of text that a page shows for the markdown, as
// they are between the markup. Code is not among them.
func shownTexts(source []byte) []string {
	var texts []string
	// The walker returns no error of its own.
	_ = ast.Walk(markdown.Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if kind := node.Kind(); kind == ast.KindCodeSpan || kind == ast.KindImage {
			return ast.WalkSkipChildren, nil
		}
		if entering && startsText(node) {
			texts = append(texts, wholeText(node, source))
		}
		return ast.WalkContinue, nil
	})
	return texts
}

// The parser cuts a text where markup could have been, as at the _ of #a_b.
// startsText reports whether the node is the first piece of a text.
func startsText(node ast.Node) bool {
	previous := node.PreviousSibling()
	return node.Kind() == ast.KindText && (previous == nil || previous.Kind() != ast.KindText)
}

// wholeText returns the text that starts with the node, as a page shows it.
func wholeText(node ast.Node, source []byte) string {
	var whole []byte
	for ; node != nil; node = node.NextSibling() {
		piece, ok := node.(*ast.Text)
		if !ok {
			break
		}
		whole = append(whole, piece.Segment.Value(source)...)
		if piece.SoftLineBreak() || piece.HardLineBreak() {
			whole = append(whole, '\n')
		}
	}
	return string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(whole))))
}
