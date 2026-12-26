package core

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestValidShortID(t *testing.T) {
	for range 50 {
		if id := NewShortID(); !ValidShortID(id) {
			t.Errorf("ValidShortID(%q) = false", id)
		}
	}
	for _, id := range []string{"", "abc12", "abc1234", "ABC123", "abcdi1", "abcl12", "abco12", "abcu12", "abc 12", "abc-12", "абвгде"} {
		if ValidShortID(id) {
			t.Errorf("ValidShortID(%q) = true", id)
		}
	}
}

func TestValidSource(t *testing.T) {
	for _, source := range []string{SourceCLI, SourceWeb, SourceAPI, ""} {
		if !ValidSource(source) {
			t.Errorf("ValidSource(%q) = false", source)
		}
	}
	for _, source := range []string{"CLI", "mobile", " cli"} {
		if ValidSource(source) {
			t.Errorf("ValidSource(%q) = true", source)
		}
	}
}

func TestAppendKeepsTheRevisionAsMade(t *testing.T) {
	note := EmptyNote(newID(), "x7k2m9")
	at := time.Date(2026, 12, 16, 10, 15, 30, 0, time.UTC)
	// Content that another witt kept is not cleaned again: here that would
	// drop the frontmatter that is part of the text.
	content := "---\nid: b\n---\n# Plan #work"
	got, err := note.Append(Revision{Number: 1, Content: content, Reason: "why", Source: SourceAPI, CreatedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	want := Revision{NoteID: note.ID, Number: 1, Content: content, Reason: "why", Source: SourceAPI, Actor: Actor{Type: ActorAgent}, CreatedAt: at}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("revision = %+v, want %+v", got, want)
	}
	if note.Revision != 1 || note.Content != want.Content || !reflect.DeepEqual(note.Tags, []string{"work"}) || !note.UpdatedAt.Equal(at) {
		t.Errorf("note = %+v, want it at the revision", note)
	}
}

func TestAppendRefusesWhatWittWouldNotMake(t *testing.T) {
	for name, revision := range map[string]Revision{
		"a skipped number": {Number: 3, Content: "text"},
		"the same number":  {Number: 1, Content: "text"},
		"unknown source":   {Number: 2, Content: "text", Source: "mobile"},
		"no content":       {Number: 2, Content: " \n"},
		"broken text":      {Number: 2, Content: "a\xffb"},
		"broken reason":    {Number: 2, Content: "text", Reason: "a\xffb"},
		"unknown author":   {Number: 2, Content: "text", Actor: Actor{Type: "robot"}},
	} {
		note := Note{Revision: 1, Content: "one"}
		_, err := note.Append(revision)
		if e, ok := errors.AsType[Error](err); !ok || e.Kind != Invalid {
			t.Errorf("%s: %v, want invalid", name, err)
		}
		if note.Revision != 1 || note.Content != "one" {
			t.Errorf("%s: note = %+v, want unchanged", name, note)
		}
	}
}

func TestTitle(t *testing.T) {
	for content, want := range map[string]string{
		"\n\n# Plan\n\ntext":                     "Plan",
		"**Lead** agent `v2` ~~old~~":            "Lead agent v2 old",
		"See [the *docs*](https://example.com)!": "See the docs!",
		"#witt notes":                            "witt notes",
		"# Plan #witt":                           "Plan #witt",
		"1. Plan":                                "1. Plan",
		"## 2026. Plan":                          "2026. Plan",
		"Learn C #":                              "Learn C #",
		"Plan ![logo](x.png)":                    "Plan",
		"- item":                                 "- item",
		"snake_case_name and 2 * 3 * 4":          "snake_case_name and 2 * 3 * 4",
		"![a chart](https://example.com/c.png)\nx": "![a chart](https://example.com/c.png)",
		"| a | b |\n| - | - |":                     "| a | b |",
	} {
		if got := (Note{Content: content}).Title(); got != want {
			t.Errorf("title of %q = %q, want %q", content, got, want)
		}
	}
}
