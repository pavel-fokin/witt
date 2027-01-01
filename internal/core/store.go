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

	// Notes returns the user's notes that are not deleted, the most recently
	// updated first.
	Notes(ctx context.Context, userID uuid.UUID) ([]Note, error)
	// DeletedNotes returns the user's notes deleted at or after since, the most
	// recently deleted first.
	DeletedNotes(ctx context.Context, userID uuid.UUID, since time.Time) ([]Note, error)
	// Note returns ErrNotFound if the user has no note with the short id, or
	// the note is deleted.
	Note(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)
	// DeletedNote returns ErrNotFound if the user has no deleted note with the
	// short id.
	DeletedNote(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)

	// NoteByID returns the note with the UUID, of any user, deleted or not, or
	// ErrNotFound.
	NoteByID(ctx context.Context, noteID uuid.UUID) (Note, error)

	// Record adds the event to the log of its user and writes the note as Apply
	// gives it after the event, both or neither. It returns that note. It returns
	// ErrShortIDTaken for a note.created with the short id of another note of the
	// user, and then writes nothing, and ErrRevisionConflict for an event that
	// does not follow.
	Record(ctx context.Context, event Event) (Note, error)
	// RecordView adds an event of a saved view to the log of its user.
	RecordView(ctx context.Context, event Event) error
	// SavedViews returns the user's views, the deleted ones too, in the order in
	// which they were first saved.
	SavedViews(ctx context.Context, userID uuid.UUID) ([]SavedView, error)
	// Event returns the event with the id, of any user, without its place in the
	// order, or ErrNotFound.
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
	// Unnumbered returns the user's events that have no number, in the order
	// they were added, so that each follows what it needs.
	Unnumbered(ctx context.Context, userID uuid.UUID) ([]Event, error)
	// NoteEvents returns the user's events of a note, with their numbers, in the
	// order they were added.
	NoteEvents(ctx context.Context, userID, noteID uuid.UUID) ([]Event, error)
	// RemoveEvents takes events of a note out of the log, and writes the note as
	// those that are left give it, or removes it if none is left.
	RemoveEvents(ctx context.Context, userID, noteID uuid.UUID, ids []uuid.UUID) error

	// Revisions returns the revisions of a note, which its text events give, the
	// newest first.
	Revisions(ctx context.Context, userID, noteID uuid.UUID) ([]Revision, error)
	// Revision returns ErrNotFound if the note has no revision with the number.
	Revision(ctx context.Context, userID, noteID uuid.UUID, number int) (Revision, error)
	// TextEventID returns the id of the event that gave a note the revision with
	// the number, or ErrNotFound.
	TextEventID(ctx context.Context, userID, noteID uuid.UUID, number int) (uuid.UUID, error)
	// ReadCounts returns how often each author has read a note: the user first,
	// then other persons, then the others, each time the one who read most first.
	ReadCounts(ctx context.Context, userID, noteID uuid.UUID) ([]ReadCount, error)
	// UnreadNotes returns the ids of the user's notes whose latest text came
	// through the CLI or the API, or from another person, and was not read by the
	// user. A text from before the first recorded read of the user is not among
	// them.
	UnreadNotes(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)

	// InTx runs fn with a Store whose changes are all kept, or all undone if fn
	// fails. fn must use only that Store.
	InTx(ctx context.Context, fn func(Store) error) error
	// View runs fn with a Store that sees the database as it is at one moment.
	// fn must only read from it, and use only it. Others can write meanwhile.
	View(ctx context.Context, fn func(Store) error) error
}
