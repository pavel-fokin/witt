package core

import (
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// noteAddress starts the address of a link to a note, which ends with its
// short id, the same in every witt. web/src/note-links.ts reads the same.
const noteAddress = "witt://notes/"

// NoteID returns the short id in the address of a link to a note. Another text,
// such as an id, is returned as it is.
func NoteID(text string) string { return strings.TrimPrefix(text, noteAddress) }

// FindLinks returns the short ids of the notes that a markdown text links to,
// other than self: once each, in the order of the text. A link in code, or an
// id that is only written, is none.
func FindLinks(content, self string) []string {
	if !strings.Contains(content, noteAddress) {
		return nil
	}
	source := []byte(content)
	var links []string
	// The walker returns no error of its own.
	_ = ast.Walk(markdown.Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		var address string
		switch link := node.(type) {
		case *ast.Link:
			address = string(link.Destination)
		case *ast.AutoLink:
			address = string(link.URL(source))
		}
		id, ok := strings.CutPrefix(address, noteAddress)
		if entering && ok && ValidShortID(id) && id != self && !slices.Contains(links, id) {
			links = append(links, id)
		}
		return ast.WalkContinue, nil
	})
	return links
}
