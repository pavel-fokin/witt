package core

import (
	"slices"
	"testing"
)

func TestParseTags(t *testing.T) {
	tests := []struct {
		list string
		want []string
	}{
		{"", nil},
		{" , ", nil},
		{" Idea, b-2,,idea ", []string{"idea", "b-2"}},
		{"Идея,2026", []string{"идея", "2026"}},
	}
	for _, tt := range tests {
		got, err := ParseTags(tt.list)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("ParseTags(%q) = %q, %v, want %q", tt.list, got, err, tt.want)
		}
	}
	for _, list := range []string{"two words", "a_b", "-a", "#a", "a,[b]"} {
		if got, err := ParseTags(list); err == nil {
			t.Errorf("ParseTags(%q) = %q, want an error", list, got)
		}
	}
}

func TestFindTags(t *testing.T) {
	tests := []struct {
		name, content string
		want          []string
	}{
		{"none", "text", nil},
		{"last line", "# Title\n\ntext\n\n#witt #go", []string{"witt", "go"}},
		{"first line", "#idea", []string{"idea"}},
		{"in a sentence", "about #go, and (#witt).", []string{"go", "witt"}},
		{"in a heading and a list", "# On #go\n\n- one #witt\n  - two #b-2", []string{"go", "witt", "b-2"}},
		{"after a list", "- one\n- two\n\n#go", []string{"go"}},
		{"any alphabet and case", "#Идея #идея #ÉTÉ #日本", []string{"идея", "été", "日本"}},
		{"bold and in a link", "**#go** [#witt](https://a.b)", []string{"go", "witt"}},
		{"in a table", "| a | b |\n| - | - |\n| #go |#witt|", []string{"go", "witt"}},
		{"in emphasis", "_#go_ __#witt__ *#b*", []string{"go", "witt", "b"}},
		{"after other spaces", "a\u00a0#go\u3000#日本", []string{"go", "日本"}},
		{"escaped, which shows the same", "\\#go a \\#witt", []string{"go", "witt"}},
		{"a year is none, but with a letter it is", "#123 #2026 #2026-q1", []string{"2026-q1"}},
		{"headings", "# a\n\n## b", nil},
		{"inside a word", "a#b https://a.b/#c &#8212; ##d", nil},
		{"with an underscore", "#a_b #a__b", nil},
		{"not starting with a hyphen", "#-a", nil},
		{"address of a link", "[a](#b) [c]\n\n[c]: #d", nil},
		{"struck through", "a ~~#go~~ ~~b #witt~~", []string{"go", "witt"}},
		{"in a task and a footnote", "- [ ] #go [^1]\n\n[^1]: #witt", []string{"go", "witt"}},
		{"after a bar that is no table", "a|#go", nil},
		{"right after code or a link, as a page shows it", "`x`#go [a](b)#witt", []string{"go", "witt"}},
		{"in the markup of another word", "2 *#a a_#b foo\\*#c", nil},
		{"text of an image", "![#a](b.png)", nil},
		{"after an encoded space", "&#x20;#go&nbsp;#witt", []string{"go", "witt"}},
		{"on lines of one paragraph", "a\n#go  \n#witt", []string{"go", "witt"}},
		{"code", "`#a` `` ` #b ``\n\n```sh\n#c\n```\n\n    #d\n\n- one\n\n  ~~~\n  #e\n  ~~~", nil},
		{"CRLF", "a\r\n#go\r\n#witt\r\n", []string{"go", "witt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FindTags(tt.content); !slices.Equal(got, tt.want) {
				t.Errorf("FindTags(%q) = %q, want %q", tt.content, got, tt.want)
			}
		})
	}
}
