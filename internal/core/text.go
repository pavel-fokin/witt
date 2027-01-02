package core

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Text returns the note as markdown: YAML frontmatter, then the content. More are
// lines for the frontmatter after that of the id. A short id has no characters
// that YAML would need quotes for.
func (n Note) Text(more ...string) string {
	lines := append([]string{"---", "id: " + n.ShortID}, more...)
	return strings.Join(append(lines, "---", "", n.Content, ""), "\n")
}

// cleanContent drops the blank lines around the content of a note. Frontmatter
// with an id is dropped too, so that the Text of a note can be its new content.
func cleanContent(input string) (string, error) {
	if !utf8.ValidString(input) {
		return "", Errorf(Invalid, "the text is not UTF-8")
	}
	content := trimBlankLines(dropFrontmatter(trimBlankLines(input)))
	if strings.TrimSpace(content) == "" {
		return "", Errorf(Invalid, "no content")
	}
	return content, nil
}

// frontmatter matches the frontmatter and the blank lines after it. Its group
// is the YAML between the `---` lines.
var frontmatter = regexp.MustCompile(`\A---\r?\n((?:.*\n)*?)---\r?(?:\n(?:\s*\n)?|\z)`)

// dropFrontmatter removes the frontmatter that Text gives a note. A block
// without an id, or one that is not valid YAML, is content.
func dropFrontmatter(text string) string {
	match := frontmatter.FindStringSubmatch(text)
	if match == nil {
		return text
	}
	var fields struct {
		ID yaml.Node `yaml:"id"`
	}
	if err := yaml.Unmarshal([]byte(match[1]), &fields); err != nil {
		return text
	}
	if fields.ID.Kind != yaml.ScalarNode || fields.ID.Value == "" {
		return text
	}
	return text[len(match[0]):]
}

var blankLines = regexp.MustCompile(`\A\s*\z|\A\s*\n|\n\s*\z`)

// trimBlankLines drops the blank lines around a text, but not the indentation
// of its first line.
func trimBlankLines(text string) string {
	return blankLines.ReplaceAllString(text, "")
}
