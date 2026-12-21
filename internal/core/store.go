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

// Store keeps the users, their notes and the revisions of the notes.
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
	// CreateNote returns ErrShortIDTaken if a note of the same user has the short id.
	CreateNote(ctx context.Context, note Note) error
	// UpdateNote saves the next revision of a note. It returns
	// ErrRevisionConflict if the note in the store is not one revision behind.
	UpdateNote(ctx context.Context, note Note) error

	// SetNote overwrites the revision, tags, content and time of the note with
	// note.ID, without the check that UpdateNote makes. It returns ErrNotFound
	// if there is no such note.
	SetNote(ctx context.Context, note Note) error

	// SetDeletedAt marks the user's note with the short id as deleted at the
	// time. It returns ErrNotFound if the user has no such note, or it is
	// deleted already.
	SetDeletedAt(ctx context.Context, userID uuid.UUID, shortID string, at time.Time) error
	// ClearDeletedAt makes a deleted note live again. It returns ErrNotFound if
	// the user has no such note, or it is not deleted.
	ClearDeletedAt(ctx context.Context, userID uuid.UUID, shortID string) error

	CreateRevision(ctx context.Context, revision Revision) error
	// Revisions returns the revisions of a note, the newest first.
	Revisions(ctx context.Context, noteID uuid.UUID) ([]Revision, error)
	// DeleteRevisionsAfter deletes the revisions of a note with a number
	// greater than number.
	DeleteRevisionsAfter(ctx context.Context, noteID uuid.UUID, number int) error
	// Revision returns ErrNotFound if the note has no revision with the number.
	Revision(ctx context.Context, noteID uuid.UUID, number int) (Revision, error)

	// InTx runs fn with a Store whose changes are all kept, or all undone if fn
	// fails. fn must use only that Store.
	InTx(ctx context.Context, fn func(Store) error) error
}
