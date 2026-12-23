package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
	err = s.q.QueryRowContext(ctx, `SELECT seq, receipt FROM events WHERE user_id = ? AND seq IS NOT NULL ORDER BY seq DESC LIMIT 1`,
		userID).Scan(&seq, &receipt)
	if errors.Is(err, sql.ErrNoRows) {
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

func (s store) Unnumbered(ctx context.Context, userID uuid.UUID) ([]core.Event, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+`WHERE user_id = ? AND seq IS NULL ORDER BY rowid`, userID)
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
