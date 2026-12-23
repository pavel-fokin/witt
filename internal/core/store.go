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

// Store keeps the users, the log of what they did and the notes that follow
// from it.
type Store interface {
	// User returns ErrNotFound if no user has the username, which it takes as
	// stored, in lowercase.
	User(ctx context.Context, username string) (User, error)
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
	// AllNotes is Notes with the deleted notes too, which have DeletedAt.
	AllNotes(ctx context.Context, userID uuid.UUID) ([]Note, error)
	// DeletedNotes returns the user's notes deleted at or after since, the most
	// recently deleted first.
	DeletedNotes(ctx context.Context, userID uuid.UUID, since time.Time) ([]Note, error)
	// Note returns ErrNotFound if the user has no note with the short id, or
	// the note is deleted.
	Note(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)
	// DeletedNote returns ErrNotFound if the user has no deleted note with the
	// short id.
	DeletedNote(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)

	// Record adds the event to the log of its user and writes the note as Apply
	// gives it after the event, both or neither. It returns that note. It returns
	// ErrShortIDTaken for a note.created with the short id of another note of the
	// user, and then writes nothing, and ErrRevisionConflict for an event that
	// does not follow.
	Record(ctx context.Context, event Event) (Note, error)

	// Revisions returns the revisions of a note, which its text events give, the
	// newest first.
	Revisions(ctx context.Context, userID, noteID uuid.UUID) ([]Revision, error)
	// Revision returns ErrNotFound if the note has no revision with the number.
	Revision(ctx context.Context, userID, noteID uuid.UUID, number int) (Revision, error)
	// DeleteRevisionsAfter takes the edits after revision number out of the log
	// and returns the note as the events that are left give it.
	DeleteRevisionsAfter(ctx context.Context, userID, noteID uuid.UUID, number int) (Note, error)

	// InTx runs fn with a Store whose changes are all kept, or all undone if fn
	// fails. fn must use only that Store.
	InTx(ctx context.Context, fn func(Store) error) error
}
