package core

import (
	"slices"
	"testing"
	"time"
)

func TestFindLinks(t *testing.T) {
	tests := []struct {
		name, content string
		want          []string
	}{
		{"none", "text", nil},
		{"in the order of the text, once each", "[b](witt://notes/bbbbbb) [a](witt://notes/aaaaaa) [b again](witt://notes/bbbbbb)", []string{"bbbbbb", "aaaaaa"}},
		{"by reference and as an autolink", "[a][ref] <witt://notes/bbbbbb>\n\n[ref]: witt://notes/aaaaaa", []string{"aaaaaa", "bbbbbb"}},
		{"in a list and a table", "- [a](witt://notes/aaaaaa)\n\n| x |\n| - |\n| [b](witt://notes/bbbbbb) |", []string{"aaaaaa", "bbbbbb"}},
		{"the note itself", "[me](witt://notes/self00) [a](witt://notes/aaaaaa)", []string{"aaaaaa"}},
		{"an id that is only written", "witt://notes/aaaaaa and aaaaaa", nil},
		{"in code", "`[a](witt://notes/aaaaaa)`\n\n```\n[b](witt://notes/bbbbbb)\n```", nil},
		{"an image", "![a](witt://notes/aaaaaa)", nil},
		{"not a note id", "[a](witt://notes/AAAAAA) [b](witt://notes/abc) [c](witt://notes/aaaaaa/x) [d](https://a.b/witt://notes/aaaaaa)", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FindLinks(tt.content, "self00"); !slices.Equal(got, tt.want) {
				t.Errorf("FindLinks(%q) = %q, want %q", tt.content, got, tt.want)
			}
		})
	}
}

func TestNoteLinksFollowItsContent(t *testing.T) {
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	note, err := NewNote(newID(), "[a](witt://notes/aaaaaa)", at)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(note.Links, []string{"aaaaaa"}) {
		t.Errorf("new note links = %q, want [aaaaaa]", note.Links)
	}
	first := note.Snapshot("", Actor{}, SourceCLI, at)
	if _, err := note.Edit("[b](witt://notes/bbbbbb) [me](witt://notes/"+note.ShortID+")", at); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(note.Links, []string{"bbbbbb"}) {
		t.Errorf("edited note links = %q, want [bbbbbb]", note.Links)
	}
	if got := note.At(first).Links; !slices.Equal(got, []string{"aaaaaa"}) {
		t.Errorf("links at revision 1 = %q, want [aaaaaa]", got)
	}
	if _, err := note.Append(Revision{Number: 3, Content: "no links"}); err != nil {
		t.Fatal(err)
	}
	if note.Links != nil {
		t.Errorf("appended note links = %q, want none", note.Links)
	}
}
