package server

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/pavel-fokin/witt/internal/core"
)

type userJSON struct {
	Username string `json:"username"`
	Trash    bool   `json:"trash"`   // whether this API deletes and restores notes
	SignOut  bool   `json:"signOut"` // whether the request is by a session, which can end
}

type noteSummaryJSON struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	Revision  int      `json:"revision"`
	Hash      string   `json:"hash"` // SHA-256 of the content, in lowercase hex
	UpdatedAt string   `json:"updatedAt"`
}

// deletedSummaryJSON is a summary that tells when the note was deleted.
type deletedSummaryJSON struct {
	noteSummaryJSON
	DeletedAt *string `json:"deletedAt"` // null for a live note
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
	Title   string   `json:"title"`
	Tags    []string `json:"tags"`
	Content string   `json:"content"`
}

// newNoteJSON is what a client sends to make a note.
type newNoteJSON struct {
	Content string          `json:"content"`
	Reason  string          `json:"reason"`
	Tags    json.RawMessage `json:"tags"` // refused in any form: tags are written in the content
}

// editJSON is what a client sends to change a note.
type editJSON struct {
	newNoteJSON
	Revision int    `json:"revision"`
	Hash     string `json:"hash"` // of the content the edit started from, "" to not check
}

type patchJSON struct {
	Edits    json.RawMessage `json:"edits"`
	Reason   string          `json:"reason"`
	Revision int             `json:"revision"`
	Hash     string          `json:"hash"`
	Tags     json.RawMessage `json:"tags"`
}

// fullRevisionJSON is a revision with its content, as one witt sends it to
// another.
type fullRevisionJSON struct {
	Number    int        `json:"number"`
	Content   string     `json:"content"`
	Reason    string     `json:"reason"`
	Source    string     `json:"source"`
	Actor     core.Actor `json:"actor,omitzero"` // who made it, optional
	CreatedAt string     `json:"createdAt"`
}

// appendJSON is what another witt sends to add revisions to a note.
type appendJSON struct {
	After     int                `json:"after"`
	Revisions []fullRevisionJSON `json:"revisions"`
}

type errorJSON struct {
	Error string `json:"error"`
}

func toNoteSummary(n core.Note) noteSummaryJSON {
	return noteSummaryJSON{n.ShortID, n.Title(), tagsOf(n.Tags), n.Revision, core.ContentHash(n.Content), timestamp(n.UpdatedAt)}
}

func toDeletedSummary(n core.Note) deletedSummaryJSON {
	s := deletedSummaryJSON{noteSummaryJSON: toNoteSummary(n)}
	if n.Deleted() {
		at := timestamp(n.DeletedAt)
		s.DeletedAt = &at
	}
	return s
}

func toNote(n core.Note) noteJSON {
	return noteJSON{toNoteSummary(n), n.Content}
}

func toRevisionSummary(r core.Revision) revisionSummaryJSON {
	return revisionSummaryJSON{r.Number, r.Reason, r.Source, timestamp(r.CreatedAt), utf8.RuneCountInString(r.Content)}
}

func toFullRevision(r core.Revision) fullRevisionJSON {
	return fullRevisionJSON{r.Number, r.Content, r.Reason, r.Source, r.Actor, timestamp(r.CreatedAt)}
}

// toRevisions reads the revisions that another witt sent.
func toRevisions(in []fullRevisionJSON) ([]core.Revision, error) {
	out := make([]core.Revision, len(in))
	for i, r := range in {
		created, err := time.Parse(time.RFC3339, r.CreatedAt)
		if err != nil {
			return nil, core.Errorf(core.Invalid, "The time of revision %d is not a date like 2026-12-16T10:15:30.000Z.", r.Number)
		}
		out[i] = core.Revision{Number: r.Number, Content: r.Content, Reason: r.Reason, Source: r.Source, Actor: r.Actor, CreatedAt: created}
	}
	return out, nil
}

// toRevision takes a revision and the note as it was in it.
func toRevision(n core.Note, r core.Revision) revisionJSON {
	return revisionJSON{toRevisionSummary(r), n.Title(), tagsOf(n.Tags), n.Content}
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
