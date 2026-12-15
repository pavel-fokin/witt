package main

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// document is the text of a note: YAML frontmatter, if any, and the content.
// The frontmatter is kept as a YAML node, so that fields witt does not know
// stay as they are.
type document struct {
	front   string     // the frontmatter as written, with its `---` lines
	fields  *yaml.Node // the frontmatter parsed, a mapping
	edited  bool       // fields have changed and front is out of date
	content string
}

// frontmatter matches the frontmatter and the blank lines after it. Its group
// is the YAML between the `---` lines.
var frontmatter = regexp.MustCompile(`\A---\r?\n((?:.*\n)*?)---\r?(?:\n(?:\s*\n)?|\z)`)

// parseDocument splits a text into frontmatter and content. A block that is
// not a valid YAML mapping is content, like one that is never closed.
func parseDocument(text string) document {
	match := frontmatter.FindStringSubmatch(text)
	if match == nil {
		return document{content: text}
	}
	front, header := match[0], match[1]
	fields, ok := parseMapping(header)
	if !ok {
		return document{content: text}
	}
	return document{front: front, fields: fields, content: text[len(front):]}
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

// text returns the document as it is written to a file.
func (d document) text() (string, error) {
	if !d.edited {
		return d.front + d.content, nil
	}
	header, err := yaml.Dump(d.fields, yaml.WithLineWidth(-1))
	if err != nil {
		return "", err
	}
	return "---\n" + string(header) + "---\n\n" + d.content, nil
}

// id returns the id as written in the frontmatter, or "" if it has none.
func (d document) id() string {
	if node := d.field("id"); node != nil && node.Kind == yaml.ScalarNode {
		return printable(node.Value)
	}
	return ""
}

// setID adds the id to the frontmatter if it has none.
func (d *document) setID(id string) {
	if d.id() == "" {
		d.setField("id", scalar(id))
	}
}

func (d document) tags() []string {
	node := d.field("tags")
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
func (d *document) setTags(tags []string) {
	if len(tags) == 0 {
		d.setField("tags", nil)
		return
	}
	list := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, tag := range tags {
		list.Content = append(list.Content, scalar(tag))
	}
	d.setField("tags", list)
}

// title returns the first non-blank line of the content without leading #s.
func (d document) title() string {
	line, _, _ := strings.Cut(strings.TrimSpace(d.content), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}

func (d *document) setContent(content string) {
	if d.front != "" && !strings.HasSuffix(d.front, "\n") {
		d.front += "\n"
	}
	d.content = content + "\n"
}

// field returns the value of a frontmatter field, or nil if it is not there.
func (d document) field(key string) *yaml.Node {
	if i := d.fieldIndex(key); i >= 0 {
		return d.fields.Content[i+1]
	}
	return nil
}

// setField sets a frontmatter field, or removes it if value is nil.
func (d *document) setField(key string, value *yaml.Node) {
	if d.fields == nil {
		d.fields = &yaml.Node{Kind: yaml.MappingNode}
	}
	i := d.fieldIndex(key)
	switch {
	case i < 0 && value == nil:
		return
	case i < 0:
		d.fields.Content = append(d.fields.Content, scalar(key), value)
	case value == nil:
		d.fields.Content = slices.Delete(d.fields.Content, i, i+2)
	default:
		d.fields.Content[i+1] = value
	}
	d.edited = true
}

// fieldIndex returns where the key of a field is in the content of the mapping
// node, in which keys and values alternate, or -1.
func (d document) fieldIndex(key string) int {
	if d.fields == nil {
		return -1
	}
	for i := 0; i < len(d.fields.Content); i += 2 {
		if d.fields.Content[i].Value == key {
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
