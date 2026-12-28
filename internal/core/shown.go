package core

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// shownText is a markdown text as a page shows it, without the markup.
type shownText struct {
	// text has each block, and each line of code, on a line of its own. The
	// cells of a row share a line. Within a line there are only single spaces,
	// and a lineBreak where a paragraph is seen to go on in a new line.
	text  string
	links []shownLink
}

// shownLink is where in the text the words of a link are, and where it leads.
type shownLink struct {
	start, end int
	address    string
}

// between stands between the cells of a row. web/src/find.ts knows it.
const between = " · "

// lineBreak parts the lines of a paragraph. Those in a list or a quote are seen
// as one line.
const lineBreak = "\v"

// show returns the text that a page shows for the markdown, with its code. Raw
// HTML is shown as it is, and images are left out.
func show(content string) shownText {
	source := []byte(content)
	var out shownText
	var b bytes.Buffer
	last := byte('\n')
	write := func(piece string) {
		for _, r := range piece {
			if unicode.IsSpace(r) {
				if last == ' ' || last == '\n' || last == lineBreak[0] {
					continue
				}
				r = ' '
			}
			b.WriteRune(r)
			last = byte(min(r, unicode.MaxASCII))
		}
	}
	newLine := func() {
		if last != '\n' {
			b.WriteByte('\n')
			last = '\n'
		}
	}
	breakLine := func() {
		if last == ' ' {
			b.Truncate(b.Len() - 1)
		}
		b.WriteString(lineBreak)
		last = lineBreak[0]
	}
	writeLines := func(lines *text.Segments) {
		for i := range lines.Len() {
			newLine()
			segment := lines.At(i)
			write(string(segment.Value(source)))
		}
	}

	// Only a paragraph of the text itself is seen with its lines.
	hasLines := false
	linkStart := 0 // no link is inside of another
	// The walker returns no error of its own.
	_ = ast.Walk(markdown.Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if link, ok := node.(*ast.Link); ok {
			if entering {
				linkStart = b.Len()
			} else {
				out.links = append(out.links, shownLink{linkStart, b.Len(), string(link.Destination)})
			}
			return ast.WalkContinue, nil
		}
		if !entering {
			return ast.WalkContinue, nil
		}
		if node.Type() == ast.TypeBlock {
			hasLines = node.Kind() == ast.KindParagraph && node.Parent().Kind() == ast.KindDocument
			if node.Kind() == extast.KindTableCell && node.PreviousSibling() != nil {
				write(between)
			} else {
				newLine()
			}
		}
		switch node := node.(type) {
		case *ast.Text:
			if startsText(node) {
				for i, line := range strings.Split(wholeText(node, source), "\n") {
					if i > 0 && hasLines {
						breakLine()
					} else if i > 0 {
						write("\n")
					}
					write(line)
				}
			}
		case *ast.String:
			write(string(node.Value))
		case *ast.CodeSpan:
			for child := node.FirstChild(); child != nil; child = child.NextSibling() {
				if code, ok := child.(*ast.Text); ok {
					write(string(code.Segment.Value(source)))
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.AutoLink:
			start := b.Len()
			write(string(node.Label(source)))
			out.links = append(out.links, shownLink{start, b.Len(), string(node.URL(source))})
		case *ast.RawHTML:
			write(string(node.Segments.Value(source)))
		case *ast.HTMLBlock:
			writeLines(node.Lines())
			if node.HasClosure() {
				newLine()
				write(string(node.ClosureLine.Value(source)))
			}
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			writeLines(node.Lines())
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	out.text = b.String()
	return out
}

// withoutAddresses returns the text with zero bytes in place of the links that
// show only their address, so that everything stays at its place.
func (s shownText) withoutAddresses() string {
	text := []byte(s.text)
	for _, link := range s.links {
		if plainAddress(s.text[link.start:link.end]) == plainAddress(link.address) {
			clear(text[link.start:link.end])
		}
	}
	return string(text)
}

// plainAddress returns the part of an address that people compare.
func plainAddress(address string) string {
	plain := strings.ToLower(address)
	for _, start := range []string{"https://", "http://", "mailto:", "www."} {
		plain = strings.TrimPrefix(plain, start)
	}
	return strings.TrimRight(plain, "/")
}
