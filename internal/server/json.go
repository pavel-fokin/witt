package server

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

type userJSON struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	SignOut  bool   `json:"signOut"` // whether the request is by a session, which can end
	Sharing  bool   `json:"sharing"` // whether the person can change here who has a note
}

// openedJSON is what the page sends for a note that the person has read.
type openedJSON struct {
	Revision int `json:"revision"`
}

// authorJSON is who did something.
type authorJSON struct {
	Actor  core.Actor `json:"actor"`            // a person by their username, the one who asks without an id
	Person string     `json:"person,omitempty"` // whose agent it is, if that is not the one who asks
}

// sharingJSON tells who has a note besides the one who asks. It is empty for a
// note that is not shared.
type sharingJSON struct {
	SharedBy   string   `json:"sharedBy,omitempty"`   // the person whose note it is, if that is another
	SharedWith []string `json:"sharedWith,omitempty"` // the other people with whom that person, or the one who asks, shares it
}

type readCountJSON struct {
	authorJSON
	Count  int    `json:"count"`
	LastAt string `json:"lastAt"`
}

type noteSummaryJSON struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	Revision  int      `json:"revision"`
	Hash      string   `json:"hash"` // SHA-256 of the content, in lowercase hex
	UpdatedAt string   `json:"updatedAt"`
	sharingJSON
}

// foundJSON is a summary that tells what a query has found in the note, and the
// person whether somebody else has changed it since they read it.
type foundJSON struct {
	noteSummaryJSON
	Unread  bool     `json:"unread,omitempty"`
	Excerpt string   `json:"excerpt,omitempty"`
	Matched []string `json:"matched,omitempty"` // the words found, as the note has them
}

// deletedSummaryJSON is a summary that tells when the note was deleted.
type deletedSummaryJSON struct {
	noteSummaryJSON
	DeletedAt string `json:"deletedAt"`
}

type noteJSON struct {
	noteSummaryJSON
	Content string `json:"content"`
}

type revisionSummaryJSON struct {
	Number int    `json:"number"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	authorJSON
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
	// Base is that content itself, from the page alone: with it, what was changed
	// in the note meanwhile stays.
	Base *string `json:"base"`
	// Overwrite is for lines that were also changed meanwhile: those of the edit
	// stay, and there is no conflict.
	Overwrite bool `json:"overwrite"`
	// ID is of the edit, from the page alone, for it to be made once if it is sent
	// again.
	ID uuid.UUID `json:"id"`
}

type patchJSON struct {
	Edits    json.RawMessage `json:"edits"`
	Reason   string          `json:"reason"`
	Revision int             `json:"revision"`
	Hash     string          `json:"hash"`
	Tags     json.RawMessage `json:"tags"`
}

type errorJSON struct {
	Error string `json:"error"`
}

func toSharing(s app.Sharing) sharingJSON { return sharingJSON{s.Owner, s.Usernames()} }

func toNoteSummary(n core.Note, sharing app.Sharing) noteSummaryJSON {
	return noteSummaryJSON{n.ShortID, n.Title(), tagsOf(n.Tags), n.Revision, core.ContentHash(n.Content), timestamp(n.UpdatedAt), toSharing(sharing)}
}

func toFound(f core.Found, sharing app.Sharing, unread bool) foundJSON {
	return foundJSON{toNoteSummary(f.Note, sharing), unread, f.Excerpt, f.Matched}
}

func toDeletedSummary(n core.Note) deletedSummaryJSON {
	return deletedSummaryJSON{toNoteSummary(n, app.Sharing{}), timestamp(n.DeletedAt)}
}

func toNote(n core.Note, sharing app.Sharing) noteJSON {
	return noteJSON{toNoteSummary(n, sharing), n.Content}
}

func toRevisionSummary(r core.Revision) revisionSummaryJSON {
	return revisionSummaryJSON{r.Number, r.Reason, r.Source, authorJSON{r.Actor, r.Person}, timestamp(r.CreatedAt), utf8.RuneCountInString(r.Content)}
}

func toReadCount(c core.ReadCount) readCountJSON {
	return readCountJSON{authorJSON{c.Actor, c.Person}, c.Count, timestamp(c.LastAt)}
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

// timeFormat is that of JavaScript's Date.toISOString.
const timeFormat = "2006-01-02T15:04:05.000Z"

func timestamp(t time.Time) string { return t.UTC().Format(timeFormat) }
