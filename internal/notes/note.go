package notes

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// note is the text of a note: YAML frontmatter, if any, and the content.
// The frontmatter is kept as a YAML node, so that fields witt does not know
// stay as they are.
type note struct {
	front   string     // the frontmatter as written, with its `---` lines
	fields  *yaml.Node // the frontmatter parsed, a mapping
	edited  bool       // fields have changed and front is out of date
	content string
}

// frontmatter matches the frontmatter and the blank lines after it. Its group
// is the YAML between the `---` lines.
var frontmatter = regexp.MustCompile(`\A---\r?\n((?:.*\n)*?)---\r?(?:\n(?:\s*\n)?|\z)`)

// parseNote splits a text into frontmatter and content. A block that is
// not a valid YAML mapping is content, like one that is never closed.
func parseNote(text string) note {
	match := frontmatter.FindStringSubmatch(text)
	if match == nil {
		return note{content: text}
	}
	front, header := match[0], match[1]
	fields, ok := parseMapping(header)
	if !ok {
		return note{content: text}
	}
	return note{front: front, fields: fields, content: text[len(front):]}
}

// parseMapping parses YAML that is a single mapping or empty.
func parseMapping(text string) (mapping *yaml.Node, ok bool) {
	var docs []yaml.Node
	if err := yaml.Load([]byte(text), &docs, yaml.WithAllDocuments()); err != nil {
		return nil, false
	}
	if len(docs) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, true
	}
	root := docs[0].Content[0]
	return root, len(docs) == 1 && root.Kind == yaml.MappingNode
}

// text returns the note as it is written to a file.
func (n note) text() (string, error) {
	if !n.edited {
		return n.front + n.content, nil
	}
	header, err := yaml.Dump(n.fields, yaml.WithLineWidth(-1))
	if err != nil {
		return "", err
	}
	return "---\n" + string(header) + "---\n\n" + n.content, nil
}

// id returns the id as written in the frontmatter, or "" if it has none.
func (n note) id() string {
	if node := n.field("id"); node != nil && node.Kind == yaml.ScalarNode {
		return printable(node.Value)
	}
	return ""
}

// setID adds the id to the frontmatter if it has none.
func (n *note) setID(id string) {
	if n.id() == "" {
		n.setField("id", scalar(id))
	}
}

func (n note) tags() []string {
	node := n.field("tags")
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	var tags []string
	for _, item := range node.Content {
		if item.Kind == yaml.ScalarNode && item.Value != "" {
			tags = append(tags, item.Value)
		}
	}
	return tags
}

// setTags replaces the tags. Without tags it removes the field.
func (n *note) setTags(tags []string) {
	if len(tags) == 0 {
		n.setField("tags", nil)
		return
	}
	list := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, tag := range tags {
		list.Content = append(list.Content, scalar(tag))
	}
	n.setField("tags", list)
}

// title returns the first non-blank line of the content without leading #s.
func (n note) title() string {
	line, _, _ := strings.Cut(strings.TrimSpace(n.content), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}

func (n *note) setContent(content string) {
	if n.front != "" && !strings.HasSuffix(n.front, "\n") {
		n.front += "\n"
	}
	n.content = content + "\n"
}

// field returns the value of a frontmatter field, or nil if it is not there.
func (n note) field(key string) *yaml.Node {
	if i := n.fieldIndex(key); i >= 0 {
		return n.fields.Content[i+1]
	}
	return nil
}

// setField sets a frontmatter field, or removes it if value is nil.
func (n *note) setField(key string, value *yaml.Node) {
	if n.fields == nil {
		n.fields = &yaml.Node{Kind: yaml.MappingNode}
	}
	i := n.fieldIndex(key)
	switch {
	case i < 0 && value == nil:
		return
	case i < 0:
		n.fields.Content = append(n.fields.Content, scalar(key), value)
	case value == nil:
		n.fields.Content = slices.Delete(n.fields.Content, i, i+2)
	default:
		n.fields.Content[i+1] = value
	}
	n.edited = true
}

// fieldIndex returns where the key of a field is in the content of the mapping
// node, in which keys and values alternate, or -1.
func (n note) fieldIndex(key string) int {
	if n.fields == nil {
		return -1
	}
	for i := 0; i < len(n.fields.Content); i += 2 {
		if n.fields.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// scalar returns a YAML node for a text. It has no type tag, so that a text
// like 00123 is written as it is, without quotes.
func scalar(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: text}
}

var blankLines = regexp.MustCompile(`\A\s*\z|\A\s*\n|\n\s*\z`)

// trimBlankLines drops the blank lines around a text, but not the indentation
// of its first line.
func trimBlankLines(text string) string {
	return blankLines.ReplaceAllString(text, "")
}
