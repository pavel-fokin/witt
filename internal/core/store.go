package core

import (
	"context"
	"errors"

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
	// User returns ErrNotFound if no user has the username.
	User(ctx context.Context, username string) (User, error)
	CreateUser(ctx context.Context, user User) error

	// Notes returns the user's notes, the most recently updated first.
	Notes(ctx context.Context, userID uuid.UUID) ([]Note, error)
	// Note returns ErrNotFound if the user has no note with the short id.
	Note(ctx context.Context, userID uuid.UUID, shortID string) (Note, error)
	// CreateNote returns ErrShortIDTaken if a note of any user has the short id.
	CreateNote(ctx context.Context, note Note) error
	// UpdateNote saves the next revision of a note. It returns
	// ErrRevisionConflict if the note in the store is not one revision behind.
	UpdateNote(ctx context.Context, note Note) error

	// SetNote overwrites the revision, tags, content and time of the note with
	// note.ID, without the check that UpdateNote makes. It returns ErrNotFound
	// if there is no such note.
	SetNote(ctx context.Context, note Note) error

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
