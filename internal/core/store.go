package core

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// What a Store returns when it can't do what it is asked.
var (
	ErrNotFound         = errors.New("not found")
	ErrShortIDTaken     = errors.New("the id is taken")
	ErrRevisionConflict = errors.New("the note was changed at the same time")
)

// Where an installation stands with the exchange of events.
const (
	SyncNew    = "new"    // it has not exchanged events
	SyncJoined = "joined" // its user is that of the account it exchanges with
	SyncOld    = "old"    // it has notes from before witt exchanged events
)

// Store keeps the users, the log of what they did and the notes and saved views
// that follow from it.
type Store interface {
	// User returns ErrNotFound if no user has the username, which it takes as
	// stored, in lowercase.
	User(ctx context.Context, username string) (User, error)
	// Username returns the username of the user with the id, or ErrNotFound.
	Username(ctx context.Context, userID string) (string, error)
	// CreateUser stores the user with the password hash, if it has one.
	CreateUser(ctx context.Context, user User) error
	// SetCredentials gives the user another username and password hash. It
	// returns ErrNotFound if there is no such user.
	SetCredentials(ctx context.Context, userID uuid.UUID, username, passwordHash string) error

	// Installation returns the user that this installation of witt opens for,
	// or ErrNotFound if there is none yet.
	Installation(ctx context.Context) (User, error)
	// SetInstallation makes the user the installation's one. It replaces any
	// other.
	SetInstallation(ctx context.Context, userID uuid.UUID) error

	// Notes returns the notes that the user has and that are not deleted, the
	// most recently updated first: their own, and those shared with them.
	Notes(ctx context.Context, userID uuid.UUID) ([]Note, error)
	// DeletedNotes returns the user's own notes deleted at or after since, the most
	// recently deleted first.
	DeletedNotes(ctx context.Context, userID uuid.UUID, since time.Time) ([]Note, error)
	// Note returns one of Notes, or ErrNotFound if the user has none with the
	// short id, or the note is deleted.
	Note(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)
	// DeletedNote returns ErrNotFound if the user has no deleted note of their own
	// with the short id.
	DeletedNote(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)

	// NoteByID returns the note with the UUID, of any user, deleted or not, or
	// ErrNotFound.
	NoteByID(ctx context.Context, noteID uuid.UUID) (Note, error)

	// Record adds the event to the log of its user and writes the note as Apply
	// gives it after the event, both or neither. It returns that note. It returns
	// ErrShortIDTaken for a note.created with the short id of another note that
	// the user has, and then writes nothing, and ErrRevisionConflict for an event
	// that does not follow.
	Record(ctx context.Context, event Event) (Note, error)
	// RecordView adds an event of a saved view to the log of its user.
	RecordView(ctx context.Context, event Event) error
	// SavedViews returns the user's views, the deleted ones too, in the order in
	// which they were first saved.
	SavedViews(ctx context.Context, userID uuid.UUID) ([]SavedView, error)
	// Event returns the event with the id, of any user, without what is kept
	// beside it, or ErrNotFound.
	Event(ctx context.Context, id uuid.UUID) (Event, error)
	// EventsAfter returns the user's events that have a number larger than seq,
	// at most limit of them, in the order of their numbers.
	EventsAfter(ctx context.Context, userID uuid.UUID, seq int64, limit int) ([]Event, error)
	// Receipt returns the receipt of the user's event with the number, or
	// ErrNotFound.
	Receipt(ctx context.Context, userID uuid.UUID, seq int64) (string, error)

	// SyncState returns where the installation stands with the exchange of
	// events, one of the Sync constants, and how many times ClearNumbers has
	// run.
	SyncState(ctx context.Context) (state string, resets int64, err error)
	// Join gives the installation's user another id, in all that names the
	// user, and marks the installation as joined.
	Join(ctx context.Context, userID uuid.UUID) error
	// LastNumbered returns the number and the receipt of the user's event with
	// the largest number, or 0 and "" if none has one.
	LastNumbered(ctx context.Context, userID uuid.UUID) (seq int64, receipt string, err error)
	// SetNumber gives an event the place in the order that the hosted witt has
	// given it, with its receipt.
	SetNumber(ctx context.Context, eventID uuid.UUID, seq int64, receipt string) error
	// ClearNumbers takes the numbers and receipts from all events of the user,
	// and counts that.
	ClearNumbers(ctx context.Context, userID uuid.UUID) error
	// Unnumbered returns the events without a number that the user's witt is to
	// give, in the order they were added, so that each follows what it needs: those
	// of the user's log, and those of the notes shared with the user.
	Unnumbered(ctx context.Context, userID uuid.UUID) ([]Event, error)
	// NoteEvents returns the user's events of a note, with their numbers, in the
	// order they were added.
	NoteEvents(ctx context.Context, userID, noteID uuid.UUID) ([]Event, error)
	// RemoveEvents takes events of a note out of the log, and writes the note as
	// those that are left give it, or removes it if none is left.
	RemoveEvents(ctx context.Context, userID, noteID uuid.UUID, ids []uuid.UUID) error

	// NoteEventsAfter and LastNoteNumber are EventsAfter and LastNumbered for one
	// note of any user.
	NoteEventsAfter(ctx context.Context, noteID uuid.UUID, seq int64, limit int) ([]Event, error)
	LastNoteNumber(ctx context.Context, noteID uuid.UUID) (seq int64, receipt string, err error)
	// KeepPerson keeps the username of a user of the server, for the names of the
	// people with whom notes are shared. It is no account here.
	KeepPerson(ctx context.Context, userID uuid.UUID, username string, now time.Time) error

	// Revisions returns the revisions of a note, which its text events give, the
	// newest first.
	Revisions(ctx context.Context, userID, noteID uuid.UUID) ([]Revision, error)
	// Revision returns ErrNotFound if the note has no revision with the number.
	Revision(ctx context.Context, userID, noteID uuid.UUID, number int) (Revision, error)
	// TextEventID returns the id of the event that gave a note the revision with
	// the number, or ErrNotFound.
	TextEventID(ctx context.Context, userID, noteID uuid.UUID, number int) (uuid.UUID, error)
	// KeepEdit keeps the id of an edit of a note as made. It reports false, and
	// keeps nothing, if the note has it already, and returns an Error of kind Invalid
	// for one of another note.
	KeepEdit(ctx context.Context, id, noteID uuid.UUID) (isNew bool, err error)
	// ReadCounts returns how often each author has read a note, the one who read
	// most first: the persons, then the others.
	ReadCounts(ctx context.Context, userID, noteID uuid.UUID) ([]ReadCount, error)
	// UnreadNotes returns the ids of the notes that the user has and that have a
	// text that came through the CLI or the API, or from another person, later
	// than the last text that the user has seen. One of their own programs from
	// before the first recorded read of the user does not count.
	UnreadNotes(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)

	// Members returns with whom the notes that the user has are shared, those who
	// joined first before the others.
	Members(ctx context.Context, userID uuid.UUID) ([]Member, error)
	// IsMember reports whether the note is shared with the user.
	IsMember(ctx context.Context, noteID, userID uuid.UUID) (bool, error)
	// AddMember shares the note, which has the short id, with the user.
	AddMember(ctx context.Context, noteID uuid.UUID, shortID string, userID uuid.UUID, at time.Time) error
	// RemoveMember stops sharing the note with the user, for whom WasShared is
	// true from then on. LeaveNote is for a user who leaves by themselves. Both
	// return ErrNotFound if the user is not a member.
	RemoveMember(ctx context.Context, noteID, userID uuid.UUID, at time.Time) error
	LeaveNote(ctx context.Context, noteID, userID uuid.UUID) error
	// EndSharingOf is EndSharing for all notes of the user.
	EndSharingOf(ctx context.Context, userID uuid.UUID, at time.Time) error
	// EndSharing removes all the members and the invitations of the note.
	EndSharing(ctx context.Context, noteID uuid.UUID, at time.Time) error
	// WasShared reports whether a note with the short id was shared with the user
	// until somebody else stopped it.
	WasShared(ctx context.Context, userID uuid.UUID, shortID string) (bool, error)

	// AddInvitation keeps an invitation, with the token if it is for a link. The
	// next three return those that have not expired: to a note, for a user, and
	// the one of a link, or ErrNotFound.
	AddInvitation(ctx context.Context, invitation Invitation, token string) error
	InvitationsTo(ctx context.Context, noteID uuid.UUID, now time.Time) ([]Invitation, error)
	InvitationsFor(ctx context.Context, userID uuid.UUID, now time.Time) ([]Invitation, error)
	InvitationOf(ctx context.Context, token string, now time.Time) (Invitation, error)
	// DeleteInvitation returns ErrNotFound if the note has no such invitation.
	DeleteInvitation(ctx context.Context, noteID, id uuid.UUID) error

	// InTx runs fn with a Store whose changes are all kept, or all undone if fn
	// fails. fn must use only that Store.
	InTx(ctx context.Context, fn func(Store) error) error
	// View runs fn with a Store that sees the database as it is at one moment.
	// fn must only read from it, and use only it. Others can write meanwhile.
	View(ctx context.Context, fn func(Store) error) error
}
