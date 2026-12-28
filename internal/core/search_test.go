package core

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// noteOf returns a note with an id made of one letter.
func noteOf(letter, content string) Note {
	note := Note{ShortID: strings.Repeat(letter, 6)}
	note.setContent(content)
	return note
}

// idsOf returns the letters of the notes that a search finds, in order.
func idsOf(query string, notes ...Note) string {
	var ids strings.Builder
	for _, found := range Search(notes, query) {
		ids.WriteString(found.ShortID[:1])
	}
	return ids.String()
}

func TestSearchWords(t *testing.T) {
	tests := []struct {
		name, content, query string
		want                 bool
	}{
		{"in any order", "obsidian for an agent", "agent obsidian", true},
		{"far from each other", "obsidian\n\ntext\n\n- agent", "obsidian agent", true},
		{"all of them", "obsidian", "obsidian agent", false},
		{"any case", "Привет, ΟΔΟΣ", "ПРИВЕТ οδος", true},
		{"the start of a word", "решениями", "решени", true},
		{"the inside of a word", "useSync", "sync", true},
		{"Russian forms", "среди агентов", "агенты", true},
		{"English forms", "evaluation of a decision", "evaluating decisions", true},
		{"no forms of a short word", "они", "оно", false},
		{"ё as е", "Всё ещё", "все еще", true},
		{"е as ё", "еще", "ещё", true},
		{"й is not и", "мои", "мой", false},
		{"й of two characters", "мои\u0306", "мой", true},
		{"variants of letters", "10 μs, φ", "µS ϕ", true},
		{"marks on letters", "Gödel, Ångström, mụôn", "godel angstrom muon", true},
		{"marks in the query", "Godel", "Gödel", true},
		{"marks of their own characters", "Go\u0308del", "Gödel", true},
		{"kinds of quotes and dashes", "it’s a multi–agent «thing»", `it's multi-agent "thing"`, true},
		{"punctuation in a word", "C++ and web/src/app.tsx:18", "c++ app.tsx:18", true},
		{"a letter does not find a sign", "C and more", "c++", false},
		{"only signs", "a → b", "→", true},
		{"across bold and code", "**Lead** Engi*neer*ing `Agent`", "lead engineering agent", true},
		{"pasted markdown", "Lead **Engineering** Agent", "## **Lead Engineering** Agent:", true},
		{"a cut piece of markdown", "Lead Engineering Agent", "**Lead Engineering", true},
		{"the words of a link", "[the docs](https://example.org/x)", "docs", true},
		{"code", "```go\nfunc main() {}\n```", "func main()", true},
		{"a table", "| a | b |\n| - | - |\n| one | two |", "two one", true},
		{"raw HTML", "a <kbd>x</kbd>", "kbd", true},
		{"tags", "text\n\n#go #witt", "#witt #go", true},
		{"not the address of a link", "[the docs](https://example.org/x)", "org", false},
		{"not an address in the text", "see https://example.org/x", "org", false},
		{"not the id line that the CLI adds", "text", "id", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := idsOf(tt.query, noteOf("a", tt.content)) == "a"; got != tt.want {
				t.Errorf("%q finds %q: %v, want %v", tt.query, tt.content, got, tt.want)
			}
		})
	}
}

func TestSearchOrder(t *testing.T) {
	notes := []Note{
		noteOf("a", "T\n\nInside of xgreenx, a tea"),
		noteOf("b", "T\n\nteas are greener"),
		noteOf("c", "T\n\ntea that is green"),
		noteOf("d", "T\n\nsome **green** tea"),
		noteOf("e", "The tea, green\n\ntext"),
		noteOf("f", "T\n\ntea and green"),
		noteOf("g", "Nothing"),
	}
	if got := idsOf("green tea", notes...); got != "edcfab" {
		t.Errorf("found %q, want edcfab", got)
	}
	if got := idsOf(" ", notes...); got != "abcdefg" {
		t.Errorf("without a query found %q, want all in their order", got)
	}
}

func TestSearchInATitleThatIsATable(t *testing.T) {
	notes := []Note{noteOf("a", "T\n\ntea"), noteOf("b", "| tea | cup |\n| - | - |\n| x | y |")}
	if got := idsOf("tea", notes...); got != "ba" {
		t.Errorf("found %q, want ba", got)
	}
}

func FuzzSearch(f *testing.F) {
	f.Add("# T\n\n[a](https://www.example.com) me@example.com `x`", "https://www.")
	f.Add("мои\u0306 | a |\n| - |", "мой \u0306")
	f.Fuzz(func(t *testing.T, content, query string) {
		for _, found := range Search([]Note{noteOf("a", content)}, query) {
			if !utf8.ValidString(content) {
				return
			}
			if !utf8.ValidString(found.Excerpt) || slices.Contains(found.Matched, "") {
				t.Errorf("excerpt %q, matched %q", found.Excerpt, found.Matched)
			}
		}
	})
}

func TestSearchReferences(t *testing.T) {
	notes := []Note{
		noteOf("a", "says bbbbbb"),
		noteOf("b", "itself"),
		noteOf("c", "links [there](witt://notes/bbbbbb)"),
		noteOf("d", "to [a site](https://www.Example.com/Page/), sub.other.org"),
		noteOf("e", "to https://docs.example.com/page/2 and [mail](mailto:me@example.com)"),
	}
	tests := []struct{ name, query, want string }{
		{"an id", "bbbbbb", "bca"},
		{"an id in capitals", " BBBBBB ", "bca"},
		{"a link", "witt://notes/bbbbbb", "bca"},
		{"a link in markdown", "[a [b] (c)](witt://notes/bbbbbb)", "bca"},
		{"the page of a note", "https://witt.example/notes/bbbbbb?x#y", "bca"},
		{"the page of no note", "https://witt.example/notes/zzzzzz", ""},
		{"a link to no note", "witt://notes/zzzzzz", ""},
		{"a site", "example.com", "de"},
		{"a page", "http://example.com/page", "de"},
		{"a page with a slash", "https://www.example.com/page/2/", "e"},
		{"the start of an address", "https://docs.exam", "e"},
		{"a mail address", "me@example.com", "e"},
		{"a site that is only written", "other.org", "d"},
		{"the site of a mail address", "example.com", "de"},
		{"a start with nothing of a site yet", "https://www.", ""},
		{"nothing of a site", "mailto:/", ""},
		{"no part of another site", "ample.com", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := idsOf(tt.query, notes...); got != tt.want {
				t.Errorf("%q finds %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestSearchExcerpt(t *testing.T) {
	long := strings.Repeat("word ", 30)
	tests := []struct {
		name, content, query, excerpt string
		matched                       []string
	}{
		{"a line", "T\n\none\n\nGreen **tea** here\n\nother", "tea", "Green tea here", []string{"tea"}},
		{"cut between words", "T\n\n" + long + "Green tea " + long + long, "tea", "…word word word Green tea " + strings.TrimSpace(strings.Repeat("word ", 27)) + "…", []string{"tea"}},
		{"the most words together", "T\n\ntea\n\ngreen\n\ntea is Green\n\ntea", "green tea", "tea is Green", []string{"tea", "Green", "green"}},
		{"the phrase", "T\n\ntea is green\n\ngreen tea", "green tea", "green tea", []string{"green", "tea"}},
		{"the typed word before its forms", "T\n\nагентов\n\nагенты", "агенты", "агенты", []string{"агенты", "агентов"}},
		{"whole words", "T\n\nuseSync решениями", "sync решени", "useSync решениями", []string{"useSync", "решениями"}},
		{"a line of a paragraph", "T\nmilk\nGreen **tea** \nbread", "tea", "Green tea", []string{"tea"}},
		{"a phrase on two lines", "T\n\ntea green\nsome **green** \ntea here\nmore", "green tea", "some green tea here", []string{"green", "tea"}},
		{"the lines of an item", "T\n\n- Green\n  tea", "tea", "Green tea", []string{"tea"}},
		{"cells", "T\n\n| a | b |\n| - | - |\n| one | two |", "two", "one · two", []string{"two"}},
		{"only the title", "Green tea\n\nother", "tea", "", []string{"tea"}},
		{"under the title", "Green tea\n\nmore tea", "tea", "more tea", []string{"tea"}},
		{"a link", "T\n\nsee [the docs](https://example.com) there", "example.com", "see the docs there", []string{"the docs"}},
		{"a link in the title", "# [Docs](https://example.com)", "example.com", "", []string{"Docs"}},
		{"a link under the title before one in it", "[Docs](https://example.com)\n\n[more](https://example.com)", "example.com", "more", []string{"more"}},
		{"a link of an image", "T\n\n[![x](https://a.b/c.png)](https://example.com)", "example.com", "", nil},
		{"a link of a space", "T\n\nsee[ ](https://example.com) x", "example.com", "", nil},
		{"marks and two-character letters", "T\n\nо мои\u0306 Gödel", "мой godel", "о мои\u0306 Gödel", []string{"мои\u0306", "Gödel"}},
		{"nothing asked", "T\n\ntext", "", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found := Search([]Note{noteOf("a", tt.content)}, tt.query)
			if len(found) != 1 {
				t.Fatalf("found %d notes", len(found))
			}
			if found[0].Excerpt != tt.excerpt || !slices.Equal(found[0].Matched, tt.matched) {
				t.Errorf("excerpt %q, matched %q, want %q, %q", found[0].Excerpt, found[0].Matched, tt.excerpt, tt.matched)
			}
		})
	}
}

func TestArchivedNotesComeLast(t *testing.T) {
	archived := func(letter, content string) Note {
		note := noteOf(letter, content)
		note.ArchivedAt = time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
		return note
	}
	notes := []Note{
		archived("a", "sync"),
		noteOf("b", "title\n\nabout syncing"),
		archived("c", "title\n\nsync, see [it](witt://notes/aaaaaa)"),
		noteOf("d", "title\n\nsee [it](witt://notes/aaaaaa)"),
	}
	for query, want := range map[string]string{"sync": "bac", "aaaaaa": "adc", "witt://notes/aaaaaa": "adc"} {
		if got := idsOf(query, notes...); got != want {
			t.Errorf("%q finds %q, want %q", query, got, want)
		}
	}
}
