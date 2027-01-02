package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

func (s store) SyncState(ctx context.Context) (state string, resets int64, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT sync, resets FROM installation WHERE id = 1`).Scan(&state, &resets)
	return state, resets, notFound(err)
}

// Join gives the installation's user the id, in one transaction.
func (d *DB) Join(ctx context.Context, userID uuid.UUID) error {
	return d.inTx(ctx, func(s store) error { return s.Join(ctx, userID) })
}

func (s store) Join(ctx context.Context, userID uuid.UUID) error {
	user, err := s.Installation(ctx)
	if err != nil {
		return err
	}
	if old := user.ID; old != userID {
		// The rows that name the user are changed one table at a time, so their
		// references hold only at the end of the transaction.
		if err := s.exec(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
			return err
		}
		for _, change := range []string{
			`UPDATE users SET id = ? WHERE id = ?`,
			`UPDATE installation SET user_id = ? WHERE user_id = ?`,
			`UPDATE sessions SET user_id = ? WHERE user_id = ?`,
			`UPDATE tokens SET user_id = ? WHERE user_id = ?`,
			`UPDATE notes SET user_id = ? WHERE user_id = ?`,
			`UPDATE events SET user_id = ? WHERE user_id = ?`,
			`UPDATE events SET actor = json_set(actor, '$.id', ?) WHERE json_extract(actor, '$.type') = 'user' AND json_extract(actor, '$.id') = ?`,
		} {
			if _, err := s.q.ExecContext(ctx, change, userID, old); err != nil {
				return err
			}
		}
	}
	_, err = s.q.ExecContext(ctx, `UPDATE installation SET sync = ?`, core.SyncJoined)
	return err
}

func (s store) LastNumbered(ctx context.Context, userID uuid.UUID) (seq int64, receipt string, err error) {
	return scanLast(s.q.QueryRowContext(ctx, `SELECT seq, receipt FROM events WHERE user_id = ? AND seq IS NOT NULL ORDER BY seq DESC LIMIT 1`, userID))
}

// scanLast gives 0 and "" if there is no event with a number.
func scanLast(r row) (seq int64, receipt string, err error) {
	if err = r.Scan(&seq, &receipt); errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return seq, receipt, err
}

func (s store) SetNumber(ctx context.Context, eventID uuid.UUID, seq int64, receipt string) error {
	result, err := s.q.ExecContext(ctx, `UPDATE events SET seq = ?, receipt = ? WHERE id = ?`, seq, receipt, eventID)
	return changedRow(result, err, core.ErrNotFound)
}

// ClearNumbers clears the numbers and counts it, in one transaction.
func (d *DB) ClearNumbers(ctx context.Context, userID uuid.UUID) error {
	return d.inTx(ctx, func(s store) error { return s.ClearNumbers(ctx, userID) })
}

func (s store) ClearNumbers(ctx context.Context, userID uuid.UUID) error {
	if _, err := s.q.ExecContext(ctx, `UPDATE events SET seq = NULL, receipt = NULL WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return s.exec(ctx, `UPDATE installation SET resets = resets + 1`)
}

// The + in these two keeps SQLite from going through the whole log by its
// numbers: those of one note are found by the note.
func (s store) NoteEventsAfter(ctx context.Context, noteID uuid.UUID, seq int64, limit int) ([]core.Event, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+ofNote+`AND +seq > ?2 ORDER BY +seq LIMIT ?3`, noteID, seq, limit)
	return scanAll(rows, err, scanNumbered)
}

func (s store) LastNoteNumber(ctx context.Context, noteID uuid.UUID) (seq int64, receipt string, err error) {
	return scanLast(s.q.QueryRowContext(ctx, `SELECT seq, receipt FROM events `+ofNote+`AND +seq IS NOT NULL ORDER BY +seq DESC LIMIT 1`, noteID))
}

// ofNote is the condition for the events of the note ?1.
const ofNote = `WHERE user_id = (SELECT user_id FROM notes WHERE id = ?1) AND subject_type = 'note' AND subject_id = ?1 `

// personMark is before the username of a person who has no account here, which no
// account can have.
const personMark = "@"

func (s store) KeepPerson(ctx context.Context, userID uuid.UUID, username string, now time.Time) error {
	// Somebody had the name before, such as an account that the server has lost.
	_, err := s.q.ExecContext(ctx, `UPDATE users SET username = username || ' ' || SUBSTR(id, -12) WHERE username = ? AND id != ?`, personMark+username, userID)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `INSERT INTO users (id, username, created_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET username = excluded.username WHERE username LIKE '`+personMark+`%' AND username != excluded.username`,
		userID, personMark+username, formatTime(now))
	return err
}

func (s store) Unnumbered(ctx context.Context, userID uuid.UUID) ([]core.Event, error) {
	// The logs are named first, so that the events without a number are found by
	// the index of the numbers.
	rows, err := s.q.QueryContext(ctx, numberedEvents+`
		WHERE seq IS NULL AND user_id IN (SELECT ?1 UNION SELECT user_id FROM notes WHERE id IN `+sharedWith+`)
			AND (user_id = ?1 OR subject_id IN `+sharedWith+`)
		ORDER BY rowid`, userID)
	return scanAll(rows, err, scanNumbered)
}

func (s store) NoteEvents(ctx context.Context, userID, noteID uuid.UUID) ([]core.Event, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+`WHERE user_id = ? AND subject_type = 'note' AND subject_id = ? ORDER BY rowid`,
		userID, noteID)
	return scanAll(rows, err, scanNumbered)
}

// RemoveEvents takes the events out and writes the note, in one transaction.
func (d *DB) RemoveEvents(ctx context.Context, userID, noteID uuid.UUID, ids []uuid.UUID) error {
	return d.inTx(ctx, func(s store) error { return s.RemoveEvents(ctx, userID, noteID, ids) })
}

func (s store) RemoveEvents(ctx context.Context, userID, noteID uuid.UUID, ids []uuid.UUID) error {
	for _, id := range ids {
		result, err := s.q.ExecContext(ctx, `DELETE FROM events WHERE id = ? AND user_id = ? AND subject_id = ?`, id, userID, noteID)
		if err := changedRow(result, err, core.ErrNotFound); err != nil {
			return err
		}
	}
	// In the order they were added, each parent is before its child.
	events, err := s.NoteEvents(ctx, userID, noteID)
	if err != nil {
		return err
	}
	var note core.Note
	for _, event := range events {
		if note, err = core.Apply(note, event); err != nil {
			// Not wrapped: it is the log that is broken, not a write at the
			// same time, which the caller would leave for later without a word.
			return fmt.Errorf("the events of note %s do not give a note: %v", noteID, err)
		}
	}
	if len(events) == 0 {
		_, err := s.q.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND user_id = ?`, noteID, userID)
		return err
	}
	return s.updateNote(ctx, note)
}
