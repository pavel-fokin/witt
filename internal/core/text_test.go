package core

import "testing"

func TestCleanContent(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"text", "text", "text"},
		{"blank lines around", "\n \n  indented\n\nend  \n\n \n", "  indented\n\nend  "},
		{"frontmatter", "---\nid: a\ntags: [b]\n---\n\ntext\n", "text"},
		{"blank lines before frontmatter", "\n\n---\nid: a\n---\ntext\n", "text"},
		{"id that looks like a number", "---\nid: 00123\n---\ntext", "text"},
		{"CRLF", "---\r\nid: a\r\n---\r\n\r\ntext\r\nmore", "text\r\nmore"},
		{"no id", "---\ntags: [b]\n---\ntext", "---\ntags: [b]\n---\ntext"},
		{"empty id", "---\nid:\n---\ntext", "---\nid:\n---\ntext"},
		{"never closed", "---\nid: a\ntext", "---\nid: a\ntext"},
		{"invalid YAML", "---\nid: a\nfoo: [b\n---\ntext", "---\nid: a\nfoo: [b\n---\ntext"},
		{"not a mapping", "---\ntext\n---", "---\ntext\n---"},
		{"block later in the content", "text\n---\nid: a\n---", "text\n---\nid: a\n---"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := cleanContent(tt.input)
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	for _, input := range []string{"", " \n\n ", "---\nid: a\n---\n\n"} {
		if got, err := cleanContent(input); err == nil {
			t.Errorf("cleanContent(%q) = %q, want an error", input, got)
		}
	}
}

func TestTextIsItsOwnContent(t *testing.T) {
	for _, content := range []string{"text", "  indented\n\nend", "---\nnot: an id\n---\ntext"} {
		note := Note{ShortID: "7k3mx9", Tags: []string{"a", "2026"}, Content: content}
		if got, err := cleanContent(note.Text()); err != nil || got != content {
			t.Errorf("content of %q = %q, %v, want %q", note.Text(), got, err, content)
		}
	}
}
