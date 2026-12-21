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

const selectNotes = `SELECT id, short_id, user_id, revision, tags, links, content, updated_at, deleted_at FROM notes `

func (s store) Notes(ctx context.Context, userID uuid.UUID) ([]core.Note, error) {
	rows, err := s.q.QueryContext(ctx, selectNotes+`WHERE user_id = ? AND deleted_at IS NULL ORDER BY updated_at DESC, id DESC`, userID)
	return scanAll(rows, err, scanNote)
}

func (s store) AllNotes(ctx context.Context, userID uuid.UUID) ([]core.Note, error) {
	rows, err := s.q.QueryContext(ctx, selectNotes+`WHERE user_id = ? ORDER BY updated_at DESC, id DESC`, userID)
	return scanAll(rows, err, scanNote)
}

func (s store) DeletedNotes(ctx context.Context, userID uuid.UUID, since time.Time) ([]core.Note, error) {
	rows, err := s.q.QueryContext(ctx, selectNotes+`WHERE user_id = ? AND deleted_at >= ? ORDER BY deleted_at DESC, id DESC`, userID, formatTime(since))
	return scanAll(rows, err, scanNote)
}

func (s store) Note(ctx context.Context, userID uuid.UUID, shortID string) (core.Note, error) {
	return scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE user_id = ? AND short_id = ? AND deleted_at IS NULL`, userID, shortID))
}

func (s store) SetDeletedAt(ctx context.Context, userID uuid.UUID, shortID string, at time.Time) error {
	result, err := s.q.ExecContext(ctx, `UPDATE notes SET deleted_at = ? WHERE user_id = ? AND short_id = ? AND deleted_at IS NULL`,
		formatTime(at), userID, shortID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) ClearDeletedAt(ctx context.Context, userID uuid.UUID, shortID string) error {
	result, err := s.q.ExecContext(ctx, `UPDATE notes SET deleted_at = NULL WHERE user_id = ? AND short_id = ? AND deleted_at IS NOT NULL`,
		userID, shortID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) CreateNote(ctx context.Context, note core.Note) error {
	result, err := s.q.ExecContext(ctx, `
		INSERT INTO notes (id, short_id, user_id, revision, tags, links, content, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, short_id) DO NOTHING`,
		note.ID, note.ShortID, note.UserID, note.Revision, encodeTags(note.Tags), encodeTags(note.Links), note.Content, formatTime(note.UpdatedAt))
	return changedRow(result, err, core.ErrShortIDTaken)
}

func (s store) UpdateNote(ctx context.Context, note core.Note) error {
	result, err := s.q.ExecContext(ctx, `
		UPDATE notes SET revision = ?, tags = ?, links = ?, content = ?, updated_at = ?
		WHERE id = ? AND revision = ?`,
		note.Revision, encodeTags(note.Tags), encodeTags(note.Links), note.Content, formatTime(note.UpdatedAt), note.ID, note.Revision-1)
	return changedRow(result, err, core.ErrRevisionConflict)
}

func (s store) SetNote(ctx context.Context, note core.Note) error {
	result, err := s.q.ExecContext(ctx, `
		UPDATE notes SET revision = ?, tags = ?, links = ?, content = ?, updated_at = ?
		WHERE id = ?`,
		note.Revision, encodeTags(note.Tags), encodeTags(note.Links), note.Content, formatTime(note.UpdatedAt), note.ID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) DeleteRevisionsAfter(ctx context.Context, noteID uuid.UUID, number int) error {
	_, err := s.q.ExecContext(ctx, `DELETE FROM revisions WHERE note_id = ? AND revision > ?`, noteID, number)
	return err
}

func (s store) CreateRevision(ctx context.Context, revision core.Revision) error {
	_, err := s.q.ExecContext(ctx, `
		INSERT INTO revisions (note_id, revision, tags, content, reason, source, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		revision.NoteID, revision.Number, encodeTags(revision.Tags), revision.Content, nullable(revision.Reason), nullable(revision.Source), formatTime(revision.CreatedAt))
	return err
}

const selectRevisions = `SELECT note_id, revision, tags, content, reason, source, created_at FROM revisions `

func (s store) Revisions(ctx context.Context, noteID uuid.UUID) ([]core.Revision, error) {
	rows, err := s.q.QueryContext(ctx, selectRevisions+`WHERE note_id = ? ORDER BY revision DESC`, noteID)
	return scanAll(rows, err, scanRevision)
}

func (s store) Revision(ctx context.Context, noteID uuid.UUID, number int) (core.Revision, error) {
	return scanRevision(s.q.QueryRowContext(ctx, selectRevisions+`WHERE note_id = ? AND revision = ?`, noteID, number))
}

// row is a *sql.Row or a *sql.Rows.
type row interface{ Scan(dest ...any) error }

func scanNote(r row) (core.Note, error) {
	var note core.Note
	err := r.Scan(&note.ID, &note.ShortID, &note.UserID, &note.Revision, tagsColumn{&note.Tags}, tagsColumn{&note.Links}, &note.Content, timeColumn{&note.UpdatedAt}, optionalTimeColumn{&note.DeletedAt})
	return note, notFound(err)
}

func scanRevision(r row) (core.Revision, error) {
	var revision core.Revision
	err := r.Scan(&revision.NoteID, &revision.Number, tagsColumn{&revision.Tags}, &revision.Content, textColumn{&revision.Reason}, textColumn{&revision.Source}, timeColumn{&revision.CreatedAt})
	return revision, notFound(err)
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
