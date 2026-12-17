package server

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/pavel-fokin/witt/internal/core"
)

type userJSON struct {
	Username string `json:"username"`
}

type noteSummaryJSON struct {
	ID        string   `json:"id"`
	Slug      string   `json:"slug"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	Revision  int      `json:"revision"`
	UpdatedAt string   `json:"updatedAt"`
}

type noteJSON struct {
	noteSummaryJSON
	Content string `json:"content"`
}

type revisionSummaryJSON struct {
	Number    int    `json:"number"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	CreatedAt string `json:"createdAt"`
	Length    int    `json:"length"` // of the content, in characters
}

type revisionJSON struct {
	revisionSummaryJSON
	Slug    string   `json:"slug"`
	Title   string   `json:"title"`
	Tags    []string `json:"tags"`
	Content string   `json:"content"`
}

// newNoteJSON is what a client sends to make a note.
type newNoteJSON struct {
	Content string          `json:"content"`
	Reason  string          `json:"reason"`
	Tags    json.RawMessage `json:"tags"` // only a page from before tags were in the content sends them
}

// editJSON is what a client sends to change a note.
type editJSON struct {
	newNoteJSON
	Revision int `json:"revision"`
}

type errorJSON struct {
	Error string `json:"error"`
}

func toNoteSummary(n core.Note) noteSummaryJSON {
	return noteSummaryJSON{n.ShortID, n.Slug, n.Title(), tagsOf(n.Tags), n.Revision, timestamp(n.UpdatedAt)}
}

func toNote(n core.Note) noteJSON {
	return noteJSON{toNoteSummary(n), n.Content}
}

func toRevisionSummary(r core.Revision) revisionSummaryJSON {
	return revisionSummaryJSON{r.Number, r.Reason, r.Source, timestamp(r.CreatedAt), utf8.RuneCountInString(r.Content)}
}

// toRevision takes a revision and the note as it was in it.
func toRevision(n core.Note, r core.Revision) revisionJSON {
	return revisionJSON{toRevisionSummary(r), n.Slug, n.Title(), tagsOf(n.Tags), n.Content}
}

// tagsOf makes sure that tags are a JSON array, not null.
func tagsOf(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// each returns fn applied to every element of in, in order. The result is never
// nil, so it is a JSON array.
func each[T, U any](in []T, fn func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = fn(v)
	}
	return out
}

// timestamp formats t like JavaScript's Date.toISOString.
func timestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
