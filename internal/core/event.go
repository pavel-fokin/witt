package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The kinds of events. A note has two chains of them: its text, which is
// created and then edited, and its trash, which it is deleted to and restored
// from. An event is kept forever, so a new meaning takes a new kind.
const (
	NoteCreated  = "note.created"
	NoteEdited   = "note.edited"
	NoteDeleted  = "note.deleted"
	NoteRestored = "note.restored"
)

// SubjectNote is the type of what an event is about, when it is a note.
const SubjectNote = "note"

// Event is one thing that was done. What the notes are follows from the events.
type Event struct {
	ID     uuid.UUID
	UserID uuid.UUID // whose log it is
	// ParentID is the event that this one follows in its chain, uuid.Nil for the
	// first. So the order of an object's changes does not depend on clocks.
	ParentID    uuid.UUID
	Actor       Actor
	Kind        string
	Source      string // a Source constant, or "" if unknown
	SubjectType string
	SubjectID   uuid.UUID
	Payload     Payload
	CreatedAt   time.Time
}

// Payload is what an event says beyond who did what to which object. Which
// fields it has depends on the kind. It may get new optional ones.
type Payload struct {
	ShortID  string `json:"short_id,omitempty"` // of note.created: the id the note gets
	Revision int    `json:"revision,omitempty"` // of note.created and note.edited, as the rest
	Content  string `json:"content,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Encode returns the payload as JSON, as it is kept. Text that is not UTF-8 is
// an error, as JSON would replace its broken bytes.
func (p Payload) Encode() (string, error) {
	if !utf8.ValidString(p.Content) {
		return "", Errorf(Invalid, "the text is not UTF-8")
	}
	if !utf8.ValidString(p.Reason) {
		return "", Errorf(Invalid, "the reason is not UTF-8")
	}
	data, err := json.Marshal(p)
	return string(data), err
}

// The types of the authors.
const (
	ActorUser    = "user"    // the person
	ActorAgent   = "agent"   // an AI agent, or a program with the API token
	ActorUnknown = "unknown" // whoever has run a command without saying who
	ActorWitt    = "witt"    // witt itself, for what a sync makes
)

// Actor is who did something.
type Actor struct {
	Type string `json:"type"`
	// ID is the id of a user, or the name of an agent if it is known.
	ID string `json:"id,omitempty"`
}

var agentName = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// Valid reports whether the actor is one that witt records.
func (a Actor) Valid() bool {
	switch a.Type {
	case ActorUser:
		// Only the usual form, so that one user is always the same text.
		id, err := uuid.Parse(a.ID)
		return err == nil && id.String() == a.ID
	case ActorAgent:
		return a.ID == "" || agentName.MatchString(a.ID)
	case ActorUnknown, ActorWitt:
		return a.ID == ""
	}
	return false
}

// ActorOfSource returns the author of a change when all that is known of it is
// its source: only the person uses the page, and only a program the API.
func ActorOfSource(source string, userID uuid.UUID) Actor {
	switch source {
	case SourceWeb:
		return Actor{Type: ActorUser, ID: userID.String()}
	case SourceAPI:
		return Actor{Type: ActorAgent}
	}
	return Actor{Type: ActorUnknown}
}

// TextEvent returns the event that gives the note a revision, which follows its
// own. It makes the note, if that has none yet.
func (n Note) TextEvent(revision Revision) Event {
	event := n.event(NoteEdited, n.TextEventID, revision.Actor, revision.Source, revision.CreatedAt)
	event.Payload = Payload{Revision: revision.Number, Content: revision.Content, Reason: revision.Reason}
	if n.TextEventID == uuid.Nil {
		event.Kind, event.Payload.ShortID = NoteCreated, n.ShortID
	}
	return event
}

// TrashEvent returns the event that puts the note in the trash or takes it out,
// with NoteDeleted or NoteRestored as the kind.
func (n Note) TrashEvent(kind string, actor Actor, source string, at time.Time) Event {
	return n.event(kind, n.TrashEventID, actor, source, at)
}

func (n Note) event(kind string, parentID uuid.UUID, actor Actor, source string, at time.Time) Event {
	return Event{
		ID: newID(), UserID: n.UserID, ParentID: parentID, Actor: actor, Kind: kind, Source: source,
		SubjectType: SubjectNote, SubjectID: n.ID, CreatedAt: at,
	}
}

// Revision returns the state that a note.created or note.edited gave its note.
func (e Event) Revision() Revision {
	return Revision{
		NoteID:    e.SubjectID,
		Number:    e.Payload.Revision,
		Content:   e.Payload.Content,
		Reason:    e.Payload.Reason,
		Source:    e.Source,
		Actor:     e.Actor,
		CreatedAt: e.CreatedAt,
	}
}

// Apply returns the state of the note after the event. The note is the zero
// Note before its note.created. An event that does not follow the last one of
// its chain is an error that wraps ErrRevisionConflict.
//
// It is the one place where an event changes a note.
func Apply(note Note, event Event) (Note, error) {
	refuse := func(why string, args ...any) (Note, error) {
		return Note{}, fmt.Errorf("%w: %s %s %s", ErrRevisionConflict, event.Kind, event.ID, fmt.Sprintf(why, args...))
	}
	if event.SubjectType != SubjectNote {
		return Note{}, fmt.Errorf("%s %s is about a %q, not a note", event.Kind, event.ID, event.SubjectType)
	}
	switch {
	case event.Kind == NoteCreated && note.TextEventID != uuid.Nil:
		return refuse("is for a note that is there already")
	case event.Kind == NoteCreated:
		note = Note{ID: event.SubjectID, ShortID: event.Payload.ShortID, UserID: event.UserID}
	case note.TextEventID == uuid.Nil || note.ID != event.SubjectID || note.UserID != event.UserID:
		return refuse("is for a note that is not there")
	}

	switch event.Kind {
	case NoteCreated, NoteEdited:
		if event.ParentID != note.TextEventID {
			return refuse("does not follow the last text")
		}
		if event.Payload.Revision != note.Revision+1 {
			return refuse("has revision %d after revision %d", event.Payload.Revision, note.Revision)
		}
		// Only the blank lines that witt has always dropped: an old revision of
		// other spaces alone is kept as it is.
		if trimBlankLines(event.Payload.Content) == "" {
			return Note{}, fmt.Errorf("%s %s has no content", event.Kind, event.ID)
		}
		note.setContent(event.Payload.Content)
		note.Revision, note.UpdatedAt, note.TextEventID = event.Payload.Revision, event.CreatedAt, event.ID
	case NoteDeleted, NoteRestored:
		if event.ParentID != note.TrashEventID || note.Deleted() == (event.Kind == NoteDeleted) {
			return refuse("does not follow the last change of the trash")
		}
		note.DeletedAt = time.Time{}
		if event.Kind == NoteDeleted {
			note.DeletedAt = event.CreatedAt
		}
		note.TrashEventID = event.ID
	default:
		return Note{}, fmt.Errorf("%s has an unknown kind %q", event.ID, event.Kind)
	}
	return note, nil
}
