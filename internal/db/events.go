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

// Record adds the event and writes the note, in one transaction.
func (d *DB) Record(ctx context.Context, event core.Event) (note core.Note, err error) {
	err = d.inTx(ctx, func(s store) error {
		note, err = s.Record(ctx, event)
		return err
	})
	if err != nil {
		return core.Note{}, err
	}
	return note, nil
}

// Record is for a store in a transaction, which undoes the note if the event
// cannot be written.
func (s store) Record(ctx context.Context, event core.Event) (core.Note, error) {
	before, err := scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE user_id = ? AND id = ?`, event.UserID, event.SubjectID))
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return core.Note{}, err
	}
	note, err := core.Apply(before, event)
	if err != nil {
		return core.Note{}, err
	}
	payload, err := event.Payload.Encode()
	if err != nil {
		return core.Note{}, err
	}
	actor, err := json.Marshal(event.Actor)
	if err != nil {
		return core.Note{}, err
	}
	// The note comes first: if its short id is taken, nothing is written.
	write := s.updateNote
	if event.Kind == core.NoteCreated {
		write = s.insertNote
	}
	if err := write(ctx, note); err != nil {
		return core.Note{}, err
	}
	_, err = s.q.ExecContext(ctx, `
		INSERT INTO events (id, user_id, parent_id, actor, kind, source, subject_type, subject_id, payload, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.UserID, nullableID(event.ParentID), string(actor), event.Kind, nullable(event.Source),
		event.SubjectType, event.SubjectID, payload, formatTime(event.CreatedAt))
	if err != nil {
		return core.Note{}, err
	}
	return note, nil
}

func (s store) insertNote(ctx context.Context, note core.Note) error {
	result, err := s.q.ExecContext(ctx, `
		INSERT INTO notes (id, short_id, user_id, revision, tags, links, content, updated_at, trashed_at, text_event_id, trash_event_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, short_id) DO NOTHING`,
		note.ID, note.ShortID, note.UserID, note.Revision, encodeTags(note.Tags), encodeTags(note.Links), note.Content,
		formatTime(note.UpdatedAt), optionalTime(note.DeletedAt), note.TextEventID, nullableID(note.TrashEventID))
	return changedRow(result, err, core.ErrShortIDTaken)
}

func (s store) updateNote(ctx context.Context, note core.Note) error {
	result, err := s.q.ExecContext(ctx, `
		UPDATE notes SET revision = ?, tags = ?, links = ?, content = ?, updated_at = ?, trashed_at = ?, text_event_id = ?, trash_event_id = ?
		WHERE id = ?`,
		note.Revision, encodeTags(note.Tags), encodeTags(note.Links), note.Content, formatTime(note.UpdatedAt),
		optionalTime(note.DeletedAt), note.TextEventID, nullableID(note.TrashEventID), note.ID)
	return changedRow(result, err, core.ErrNotFound)
}

const selectEvents = `SELECT id, user_id, parent_id, actor, kind, source, subject_type, subject_id, payload, created_at FROM events `

// textEventsOf selects the events that are the revisions of a note.
const textEventsOf = selectEvents + `WHERE user_id = ? AND subject_type = 'note' AND subject_id = ? AND kind IN ('note.created', 'note.edited') `

func scanEvent(r row) (core.Event, error) {
	var event core.Event
	var actor, payload string
	err := r.Scan(&event.ID, &event.UserID, &event.ParentID, &actor, &event.Kind, textColumn{&event.Source},
		&event.SubjectType, &event.SubjectID, &payload, timeColumn{&event.CreatedAt})
	if err != nil {
		return core.Event{}, notFound(err)
	}
	if err := errors.Join(json.Unmarshal([]byte(actor), &event.Actor), json.Unmarshal([]byte(payload), &event.Payload)); err != nil {
		return core.Event{}, fmt.Errorf("event %s: %w", event.ID, err)
	}
	return event, nil
}

func scanRevision(r row) (core.Revision, error) {
	event, err := scanEvent(r)
	if err != nil {
		return core.Revision{}, err
	}
	return event.Revision(), nil
}

func (s store) Revisions(ctx context.Context, userID, noteID uuid.UUID) ([]core.Revision, error) {
	rows, err := s.q.QueryContext(ctx, textEventsOf+`ORDER BY json_extract(payload, '$.revision') DESC`, userID, noteID)
	return scanAll(rows, err, scanRevision)
}

func (s store) Revision(ctx context.Context, userID, noteID uuid.UUID, number int) (core.Revision, error) {
	return scanRevision(s.q.QueryRowContext(ctx, textEventsOf+`AND json_extract(payload, '$.revision') = ?`, userID, noteID, number))
}

// DeleteRevisionsAfter takes the edits out and writes the note, in one
// transaction.
func (d *DB) DeleteRevisionsAfter(ctx context.Context, userID, noteID uuid.UUID, number int) (note core.Note, err error) {
	err = d.inTx(ctx, func(s store) error {
		note, err = s.DeleteRevisionsAfter(ctx, userID, noteID, number)
		return err
	})
	if err != nil {
		return core.Note{}, err
	}
	return note, nil
}

func (s store) DeleteRevisionsAfter(ctx context.Context, userID, noteID uuid.UUID, number int) (core.Note, error) {
	// The rows are in the order they were added, so each parent is before its child.
	rows, err := s.q.QueryContext(ctx, selectEvents+`WHERE user_id = ? AND subject_type = 'note' AND subject_id = ? ORDER BY rowid`, userID, noteID)
	events, err := scanAll(rows, err, scanEvent)
	if err != nil {
		return core.Note{}, err
	}
	var note core.Note
	for _, event := range events {
		if event.Payload.Revision > number {
			if _, err := s.q.ExecContext(ctx, `DELETE FROM events WHERE id = ?`, event.ID); err != nil {
				return core.Note{}, err
			}
			continue
		}
		if note, err = core.Apply(note, event); err != nil {
			// Not wrapped: it is the log that is broken, not a write at the
			// same time, which the caller would leave for later without a word.
			return core.Note{}, fmt.Errorf("the events of note %s do not give a note: %v", event.SubjectID, err)
		}
	}
	if note.Revision == 0 {
		return core.Note{}, core.ErrNotFound
	}
	return note, s.updateNote(ctx, note)
}

func nullableID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}

// optionalTime is NULL for the zero time.
func optionalTime(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return nullable(formatTime(t))
}
