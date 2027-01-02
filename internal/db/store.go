package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// store runs the queries of core.Store on a database or in a transaction.
type store struct {
	q querier
	// orders is whether the events that are recorded get their place in the
	// order: see NumberEvents.
	orders bool
}

// querier is a *sql.DB or a *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const selectUsers = `SELECT id, username, COALESCE(password_hash, ''), created_at FROM users `

func scanUser(r row) (core.User, error) {
	var user core.User
	err := r.Scan(&user.ID, &user.Username, &user.PasswordHash, timeColumn{&user.CreatedAt})
	return user, notFound(err)
}

func (s store) User(ctx context.Context, username string) (core.User, error) {
	return scanUser(s.q.QueryRowContext(ctx, selectUsers+`WHERE username = ?`, username))
}

func (s store) Username(ctx context.Context, userID string) (username string, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT LTRIM(username, '`+personMark+`') FROM users WHERE id = ?`, userID).Scan(&username)
	return username, notFound(err)
}

func (s store) CreateUser(ctx context.Context, user core.User) error {
	_, err := s.q.ExecContext(ctx, `INSERT INTO users (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		user.ID, user.Username, nullable(user.PasswordHash), formatTime(user.CreatedAt))
	return err
}

func (s store) SetCredentials(ctx context.Context, userID uuid.UUID, username, passwordHash string) error {
	result, err := s.q.ExecContext(ctx, `UPDATE users SET username = ?, password_hash = ? WHERE id = ?`,
		username, nullable(passwordHash), userID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) Installation(ctx context.Context) (core.User, error) {
	return scanUser(s.q.QueryRowContext(ctx, selectUsers+`WHERE id = (SELECT user_id FROM installation WHERE id = 1)`))
}

func (s store) SetInstallation(ctx context.Context, userID uuid.UUID) error {
	_, err := s.q.ExecContext(ctx, `
		INSERT INTO installation (id, user_id) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET user_id = excluded.user_id`, userID)
	return err
}

const selectNotes = `SELECT id, short_id, user_id, revision, tags, links, content, updated_at, trashed_at, text_event_id, trash_event_id FROM notes `

// sharedWith are the notes that others share with the user ?1.
const sharedWith = `(SELECT note_id FROM members WHERE members.user_id = ?1 AND ended_at IS NULL)`

func (s store) KeepEdit(ctx context.Context, id, noteID uuid.UUID) (isNew bool, err error) {
	var of uuid.UUID
	err = s.q.QueryRowContext(ctx, `SELECT note_id FROM edits WHERE id = ?`, id).Scan(&of)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.q.ExecContext(ctx, `INSERT INTO edits (id, note_id) VALUES (?, ?)`, id, noteID)
		return err == nil, err
	}
	if err == nil && of != noteID {
		err = core.Errorf(core.Invalid, "An edit of another note has this id.")
	}
	return false, err
}

// visibleTo is the condition for the notes that the user ?1 has: their own, and
// those that others share with them.
const visibleTo = `(user_id = ?1 OR id IN ` + sharedWith + `)`

func (s store) Notes(ctx context.Context, userID uuid.UUID) ([]core.Note, error) {
	rows, err := s.q.QueryContext(ctx, selectNotes+`WHERE `+visibleTo+` AND trashed_at IS NULL ORDER BY updated_at DESC, id DESC`, userID)
	return scanAll(rows, err, scanNote)
}

func (s store) DeletedNotes(ctx context.Context, userID uuid.UUID, since time.Time) ([]core.Note, error) {
	rows, err := s.q.QueryContext(ctx, selectNotes+`WHERE user_id = ? AND trashed_at >= ? ORDER BY trashed_at DESC, id DESC`, userID, formatTime(since))
	return scanAll(rows, err, scanNote)
}

func (s store) Note(ctx context.Context, userID uuid.UUID, shortID string) (core.Note, error) {
	return scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE `+visibleTo+` AND short_id = ?2 AND trashed_at IS NULL`, userID, shortID))
}

func (s store) DeletedNote(ctx context.Context, userID uuid.UUID, shortID string) (core.Note, error) {
	return scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE user_id = ? AND short_id = ? AND trashed_at IS NOT NULL`, userID, shortID))
}

func (s store) NoteByID(ctx context.Context, noteID uuid.UUID) (core.Note, error) {
	return scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE id = ?`, noteID))
}

// row is a *sql.Row or a *sql.Rows.
type row interface{ Scan(dest ...any) error }

func scanNote(r row) (core.Note, error) {
	var note core.Note
	err := r.Scan(&note.ID, &note.ShortID, &note.UserID, &note.Revision, tagsColumn{&note.Tags}, tagsColumn{&note.Links}, &note.Content, timeColumn{&note.UpdatedAt}, optionalTimeColumn{&note.DeletedAt}, &note.TextEventID, &note.TrashEventID)
	return note, notFound(err)
}

// scanAll reads all the rows that a query has returned.
func scanAll[T any](rows *sql.Rows, err error, scan func(row) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []T
	for rows.Next() {
		one, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return core.ErrNotFound
	}
	return err
}

// changedRow returns otherwise if a statement has run but changed nothing.
func changedRow(result sql.Result, err, otherwise error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return otherwise
	}
	return err
}

// textColumn reads text, with "" for NULL.
type textColumn struct{ text *string }

func (c textColumn) Scan(value any) error {
	var text sql.NullString
	err := text.Scan(value)
	*c.text = text.String
	return err
}

func nullable(text string) sql.NullString {
	return sql.NullString{String: text, Valid: text != ""}
}

// tagsColumn reads a JSON list. An empty one is nil, as core makes it.
type tagsColumn struct{ tags *[]string }

func (c tagsColumn) Scan(value any) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("tags are %T, not text", value)
	}
	if err := json.Unmarshal([]byte(text), c.tags); err != nil {
		return err
	}
	if len(*c.tags) == 0 {
		*c.tags = nil
	}
	return nil
}

func encodeTags(tags []string) string {
	if len(tags) == 0 {
		return "[]"
	}
	text, err := json.Marshal(tags)
	if err != nil {
		panic(err) // strings can always be encoded
	}
	return string(text)
}

// timeFormat has a fixed width, so that times sort as text. The times are UTC.
const timeFormat = "2006-01-02T15:04:05.000Z"

type timeColumn struct{ time *time.Time }

func (c timeColumn) Scan(value any) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("time is %T, not text", value)
	}
	t, err := time.Parse(timeFormat, text)
	*c.time = t
	return err
}

// optionalTimeColumn reads a time, with the zero time for NULL.
type optionalTimeColumn struct{ time *time.Time }

func (c optionalTimeColumn) Scan(value any) error {
	if value == nil {
		*c.time = time.Time{}
		return nil
	}
	return timeColumn(c).Scan(value)
}

func formatTime(t time.Time) string { return t.UTC().Format(timeFormat) }
