package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The kinds of events. A note has two chains of them: its text, which is
// created and then edited, and its trash, which it is deleted to and restored
// from. A read is in neither and changes nothing. The events of a view are in no
// chain: the last one tells what the view is. An event is kept forever, so a new
// meaning takes a new kind, and one that is no longer made is still known.
const (
	NoteCreated  = "note.created"
	NoteEdited   = "note.edited"
	NoteDeleted  = "note.deleted"
	NoteRestored = "note.restored"
	NoteRead     = "note.read"
	ViewSaved    = "view.saved"
	ViewDeleted  = "view.deleted"

	// A witt of before could archive notes. These are in the logs of then, and
	// change nothing.
	NoteArchived   = "note.archived"
	NoteUnarchived = "note.unarchived"
)

// The types of what an event is about.
const (
	SubjectNote = "note"
	SubjectView = "view" // a SavedView
)

// Event is one thing that was done. What the notes and the saved views are
// follows from the events.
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
	Beside
	// Seq is the place of the event in the order of its user, which the hosted
	// witt gives, 0 until it has. Receipt is a random value made each time it
	// accepts the event, which tells it from the same one accepted again by a
	// server that was put back from a copy.
	Seq     int64
	Receipt string
}

// Beside is what is kept beside an event, as its Seq and Receipt are, and not in
// it: a witt of before does not take an event with a field that it does not know.
type Beside struct {
	// Account is the person who did it, or whose agent did, if that is not the
	// user of the log: a member of the note, uuid.Nil for the user.
	Account uuid.UUID `json:"account,omitzero"`
	// Merged says that the text has changes of others too, which its author had
	// not seen.
	Merged bool `json:"merged,omitempty"`
}

// Payload is what an event says beyond who did what to which object. Which
// fields it has depends on the kind. It may get new optional ones.
type Payload struct {
	ShortID  string `json:"short_id,omitempty"` // of note.created: the id the note gets
	Revision int    `json:"revision,omitempty"` // of note.created and note.edited, as the rest
	Content  string `json:"content,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// TextEventID is of note.read: the event that gave the text that was read.
	TextEventID uuid.UUID `json:"text_event_id,omitzero"`
	Name        string    `json:"name,omitempty"` // of view.saved, as the tags
	// Tags are separated by commas, not a list, so that two events compare with ==.
	Tags string `json:"tags,omitempty"`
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
	ActorAgent   = "agent"   // an AI agent, or a program with an API token
	ActorUnknown = "unknown" // whoever has run a command without saying who
	ActorWitt    = "witt"    // witt itself, for what a sync makes
)

// Actor is who did something.
type Actor struct {
	Type string `json:"type"`
	// ID is the id of a user, or the name of an agent if it is known.
	ID string `json:"id,omitempty"`
}

// ValidAgentName reports whether an agent can have the name.
func ValidAgentName(name string) bool { return agentName.MatchString(name) }

var agentName = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// Valid reports whether the actor is one that witt records.
func (a Actor) Valid() bool {
	switch a.Type {
	case ActorUser:
		// Only the usual form, so that one user is always the same text.
		id, err := uuid.Parse(a.ID)
		return err == nil && id.String() == a.ID
	case ActorAgent:
		return a.ID == "" || ValidAgentName(a.ID)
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

// ReadEvent returns the event that says who read a text of the note, the one
// that the event with textEventID gave. It changes nothing.
func (n Note) ReadEvent(textEventID uuid.UUID, actor Actor, source string, at time.Time) Event {
	event := n.event(NoteRead, uuid.Nil, actor, source, at)
	event.Payload.TextEventID = textEventID
	return event
}

// Bare returns the event without what is kept beside it, as two witts compare it.
func (e Event) Bare() Event {
	e.Beside, e.Seq, e.Receipt = Beside{}, 0, ""
	return e
}

// ReadCount is how often one author has read a note, and when last.
type ReadCount struct {
	Actor   Actor
	Account uuid.UUID // as in Event
	Person  string    // as in Revision
	Count   int
	LastAt  time.Time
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
		Account:   e.Account,
		CreatedAt: e.CreatedAt,
	}
}

// Check reports, with an Error of kind Invalid, an event that another witt
// sends and that no note or view could have. Whether it fits its note is for
// Apply.
func (e Event) Check() error {
	refuse := func(why string, args ...any) error {
		return Errorf(Invalid, why, args...)
	}
	// A kind begins with what it is about.
	subject, _, _ := strings.Cut(e.Kind, ".")
	switch {
	case e.ID == uuid.Nil:
		return refuse("the event has no id")
	case e.SubjectType != subject || e.SubjectID == uuid.Nil:
		return refuse("a %q cannot be about a %q", e.Kind, e.SubjectType)
	case !ValidSource(e.Source):
		return refuse("unknown source %q", e.Source)
	case !e.Actor.Valid():
		return refuse("unknown author")
	}

	// want has the fields of the payload that the kind has.
	p, want := e.Payload, Payload{}
	switch e.Kind {
	case NoteCreated:
		if e.ParentID != uuid.Nil || p.Revision != 1 || !ValidShortID(p.ShortID) {
			return refuse("a %s has no parent, revision 1 and a note id", e.Kind)
		}
		want = Payload{ShortID: p.ShortID, Revision: p.Revision, Content: p.Content, Reason: p.Reason}
	case NoteEdited:
		if e.ParentID == uuid.Nil {
			return refuse("a %s has a parent", e.Kind)
		}
		want = Payload{Revision: p.Revision, Content: p.Content, Reason: p.Reason}
	case NoteDeleted, NoteRestored, NoteArchived, NoteUnarchived:
	case NoteRead:
		if e.ParentID != uuid.Nil || p.TextEventID == uuid.Nil {
			return refuse("a %s has no parent and tells the text that was read", e.Kind)
		}
		want = Payload{TextEventID: p.TextEventID}
	case ViewSaved, ViewDeleted:
		if e.ParentID != uuid.Nil {
			return refuse("a %s has no parent", e.Kind)
		}
		if e.Kind == ViewDeleted {
			break
		}
		// Only in the form in which it is kept.
		view, err := SavedView{}.With(p.Name, strings.Split(p.Tags, ","))
		if err != nil {
			return err
		}
		want = Payload{Name: view.Name, Tags: strings.Join(view.Tags, ",")}
	default:
		return refuse("unknown kind %q", e.Kind)
	}
	if p != want {
		return refuse("the payload has fields that a %s has not", e.Kind)
	}
	_, err := p.Encode()
	return err
}

// Chain is one of the chains of a note's events.
type Chain int

const (
	NoChain Chain = iota
	TextChain
	TrashChain
)

// Chain returns the chain that the event is in.
func (e Event) Chain() Chain {
	switch e.Kind {
	case NoteCreated, NoteEdited:
		return TextChain
	case NoteDeleted, NoteRestored:
		return TrashChain
	}
	return NoChain
}

// Follows reports whether the event follows the last one of its chain in the
// note. A read is in no chain.
func (n Note) Follows(event Event) bool {
	switch event.Chain() {
	case TextChain:
		return event.ParentID == n.TextEventID
	case TrashChain:
		return event.ParentID == n.TrashEventID
	}
	return true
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
		if !note.Follows(event) {
			return refuse("does not follow the last text")
		}
		if event.Payload.Revision != note.Revision+1 {
			return refuse("has revision %d after revision %d", event.Payload.Revision, note.Revision)
		}
		// Only the blank lines that witt has always dropped: an old revision of
		// other spaces alone is kept as it is.
		if c := event.Payload.Content; strings.TrimSpace(c) == "" && trimBlankLines(c) == "" {
			return Note{}, fmt.Errorf("%s %s has no content", event.Kind, event.ID)
		}
		note.setContent(event.Payload.Content)
		note.Revision, note.UpdatedAt, note.TextEventID = event.Payload.Revision, event.CreatedAt, event.ID
	case NoteDeleted, NoteRestored:
		if !note.Follows(event) || note.Deleted() == (event.Kind == NoteDeleted) {
			return refuse("does not follow the last change of the trash")
		}
		note.DeletedAt = time.Time{}
		if event.Kind == NoteDeleted {
			note.DeletedAt = event.CreatedAt
		}
		note.TrashEventID = event.ID
	case NoteRead, NoteArchived, NoteUnarchived:
	default:
		return Note{}, fmt.Errorf("%s has an unknown kind %q", event.ID, event.Kind)
	}
	return note, nil
}
