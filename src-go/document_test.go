package main

import (
	"slices"
	"testing"
)

func TestParseDocument(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		id    string
		tags  []string
		title string
	}{
		{"no frontmatter", "\n\n## Title \nmore", "", nil, "Title"},
		{"frontmatter", "---\nid: k3f9x\ntags: [a, b]\n---\n\n# Title\n", "k3f9x", []string{"a", "b"}, "Title"},
		{"no blank line after frontmatter", "---\nid: a\n---\nTitle", "a", nil, "Title"},
		{"CRLF", "---\r\nid: a\r\ntags:\r\n  - b\r\n---\r\n\r\n# Title\r\nmore\r\n", "a", []string{"b"}, "Title"},
		{"only frontmatter", "---\nid: a\n---", "a", nil, ""},
		{"empty frontmatter", "---\n---\nTitle\n", "", nil, "Title"},
		{"values are text", "---\nid: 00123\ntags: [2026, true, null]\n---\n", "00123", []string{"2026", "true", "null"}, ""},
		{"empty id", "---\nid:\n---\nTitle\n", "", nil, "Title"},
		{"never closed", "---\nid: a\n", "", nil, "---"},
		{"invalid YAML", "---\nid: a\nfoo: [b\n---\nTitle\n", "", nil, "---"},
		{"not a mapping", "---\ntext\n---\n", "", nil, "---"},
		{"block later in the content", "Title\n---\nid: a\n---\n", "", nil, "Title"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parseDocument(tt.text)
			if got := doc.id(); got != tt.id {
				t.Errorf("id = %q, want %q", got, tt.id)
			}
			if got := doc.tags(); !slices.Equal(got, tt.tags) {
				t.Errorf("tags = %q, want %q", got, tt.tags)
			}
			if got := doc.title(); got != tt.title {
				t.Errorf("title = %q, want %q", got, tt.title)
			}
			if got := documentText(t, doc); got != tt.text {
				t.Errorf("text = %q, want it unchanged: %q", got, tt.text)
			}
		})
	}
}

func TestEditDocument(t *testing.T) {
	tests := []struct {
		name string
		text string
		edit func(*document)
		want string
	}{
		{
			"new document",
			"",
			func(d *document) { d.setID("a"); d.setTags([]string{"2026", "b"}); d.setContent("text") },
			"---\nid: a\ntags: [2026, b]\n---\n\ntext\n",
		},
		{
			"id is added and the content kept",
			"# Title\r\n\r\nno newline",
			func(d *document) { d.setID("a") },
			"---\nid: a\n---\n\n# Title\r\n\r\nno newline",
		},
		{
			"id is kept",
			"---\nid: a\n---\n\ntext\n",
			func(d *document) { d.setID("b") },
			"---\nid: a\n---\n\ntext\n",
		},
		{
			"other fields and comments are kept",
			"---\n# mine\ndate: 2026-01-02\ntags:\n  - a\nsize: 010 # octal\n---\ntext\n",
			func(d *document) { d.setTags([]string{"b"}) },
			"---\n# mine\ndate: 2026-01-02\ntags: [b]\nsize: 010 # octal\n---\n\ntext\n",
		},
		{
			"tags are removed",
			"---\nid: a\ntags: [b]\n---\n\ntext\n",
			func(d *document) { d.setTags(nil) },
			"---\nid: a\n---\n\ntext\n",
		},
		{
			"new content leaves the frontmatter as written",
			"---\nid:   a\ntags: [ b,c ]\n---",
			func(d *document) { d.setContent("text") },
			"---\nid:   a\ntags: [ b,c ]\n---\ntext\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parseDocument(tt.text)
			tt.edit(&doc)
			if got := documentText(t, doc); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestAnyIDCanBeWritten(t *testing.T) {
	for _, id := range []string{"00123", "1e100", "null", "a: b", "#a", "- a", "what [draft]", " a ", "'a'", "заметка"} {
		var doc document
		doc.setID(id)
		text := documentText(t, doc)
		if got := parseDocument(text).id(); got != id {
			t.Errorf("id %q is read back as %q from:\n%s", id, got, text)
		}
	}
}

func TestTrimBlankLines(t *testing.T) {
	tests := []struct{ text, want string }{
		{"", ""},
		{"  ", ""},
		{"\n \n  ", ""},
		{"text", "text"},
		{"\n \n  indented\n\nend  \n\n \n", "  indented\n\nend  "},
		{"\r\ntext\r\n\r\n", "text\r"},
	}
	for _, tt := range tests {
		if got := trimBlankLines(tt.text); got != tt.want {
			t.Errorf("trimBlankLines(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func documentText(t *testing.T, doc document) string {
	t.Helper()
	text, err := doc.text()
	if err != nil {
		t.Fatal(err)
	}
	return text
}
