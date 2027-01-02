package db

import (
	"context"
	"crypto/rand"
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
	if event.Kind == core.NoteCreated {
		// What is shared with a user has an id among their own notes.
		if _, err := s.Note(ctx, event.UserID, event.Payload.ShortID); err == nil {
			return core.Note{}, core.ErrShortIDTaken
		} else if !errors.Is(err, core.ErrNotFound) {
			return core.Note{}, err
		}
	}
	note, err := s.recordAlone(ctx, event)
	if err != nil {
		return core.Note{}, err
	}
	if event.Account != uuid.Nil || event.Merged {
		if _, err := s.q.ExecContext(ctx, `UPDATE events SET account_id = ?, merged = ? WHERE id = ?`, nullableID(event.Account), event.Merged, event.ID); err != nil {
			return core.Note{}, err
		}
	}
	return note, nil
}

// recordAlone is Record without what it has to do with sharing, which a
// migration to an older version knows nothing of.
func (s store) recordAlone(ctx context.Context, event core.Event) (core.Note, error) {
	before, err := scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE user_id = ? AND id = ?`, event.UserID, event.SubjectID))
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return core.Note{}, err
	}
	note, err := core.Apply(before, event)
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
	if err := s.addEvent(ctx, event); err != nil {
		return core.Note{}, err
	}
	return note, nil
}

// addEvent writes the event alone, for a store in a transaction.
func (s store) addEvent(ctx context.Context, event core.Event) error {
	payload, err := event.Payload.Encode()
	if err != nil {
		return err
	}
	actor, err := json.Marshal(event.Actor)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `
		INSERT INTO events (id, user_id, parent_id, actor, kind, source, subject_type, subject_id, payload, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.UserID, nullableID(event.ParentID), string(actor), event.Kind, nullable(event.Source),
		event.SubjectType, event.SubjectID, payload, formatTime(event.CreatedAt))
	if err != nil || !s.orders {
		return err
	}
	return s.number(ctx, event.UserID)
}

// RecordView adds the event and gives it its number, in one transaction.
func (d *DB) RecordView(ctx context.Context, event core.Event) error {
	return d.inTx(ctx, func(s store) error { return s.RecordView(ctx, event) })
}

func (s store) RecordView(ctx context.Context, event core.Event) error { return s.addEvent(ctx, event) }

// SavedViews reads the views from their events, which are few. Those that the
// hosted witt has not put in order come after those that it has, as they will
// once it does, so that every witt comes to the same views.
func (s store) SavedViews(ctx context.Context, userID uuid.UUID) ([]core.SavedView, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+`
		WHERE user_id = ? AND subject_type = 'view' ORDER BY subject_id, seq IS NULL, seq, rowid`, userID)
	events, err := scanAll(rows, err, scanNumbered)
	if err != nil {
		return nil, err
	}
	var views []core.SavedView
	for _, event := range events {
		last := len(views) - 1
		if last < 0 || views[last].ID != event.SubjectID {
			views = append(views, core.SavedView{})
			last++
		}
		views[last] = core.ApplyToView(views[last], event)
	}
	return views, nil
}

// NumberEvents makes this witt the one that puts the events in order, as the
// hosted one does: the events without a number get one, now and each time one
// is recorded, in the same transaction.
func (d *DB) NumberEvents(ctx context.Context) error {
	d.orders = true
	return d.inTx(ctx, func(s store) error {
		rows, err := s.q.QueryContext(ctx, `SELECT DISTINCT user_id FROM events WHERE seq IS NULL`)
		users, err := scanAll(rows, err, func(r row) (id uuid.UUID, err error) {
			err = r.Scan(&id)
			return id, err
		})
		if err != nil {
			return err
		}
		for _, userID := range users {
			if err := s.number(ctx, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// unnumbered is what tells the place of an event that has no number yet.
type unnumbered struct {
	id, noteID uuid.UUID
	parentID   uuid.UUID
	kind       string
}

// number gives the user's events without a number the next ones. All that are
// there get theirs, such as what a command has written past the server, so
// that no event comes before the one it follows.
func (s store) number(ctx context.Context, userID uuid.UUID) error {
	rows, err := s.q.QueryContext(ctx, `
		SELECT id, subject_id, parent_id, kind FROM events WHERE user_id = ? AND seq IS NULL ORDER BY created_at, rowid`, userID)
	events, err := scanAll(rows, err, func(r row) (e unnumbered, err error) {
		err = r.Scan(&e.id, &e.noteID, &e.parentID, &e.kind)
		return e, err
	})
	if err != nil || len(events) == 0 {
		return err
	}
	var last int64
	if err := s.q.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events WHERE user_id = ?`, userID).Scan(&last); err != nil {
		return err
	}
	for i, id := range inOrder(events) {
		if _, err := s.q.ExecContext(ctx, `UPDATE events SET seq = ?, receipt = ? WHERE id = ?`, last+int64(i)+1, rand.Text(), id); err != nil {
			return err
		}
	}
	return nil
}

// inOrder returns the ids of events, given by time, in the order of their
// numbers: the note.created of a note before all else about it, and a parent
// before its child, whatever their times say.
func inOrder(events []unnumbered) []uuid.UUID {
	byID := map[uuid.UUID]unnumbered{}
	created := map[uuid.UUID]unnumbered{} // by note
	for _, e := range events {
		byID[e.id] = e
		if e.kind == core.NoteCreated {
			created[e.noteID] = e
		}
	}
	order := make([]uuid.UUID, 0, len(events))
	seen := map[uuid.UUID]bool{}
	var place func(unnumbered)
	place = func(e unnumbered) {
		if seen[e.id] {
			return
		}
		seen[e.id] = true
		if first, ok := created[e.noteID]; ok {
			place(first)
		}
		if parent, ok := byID[e.parentID]; ok {
			place(parent)
		}
		order = append(order, e.id)
	}
	for _, e := range events {
		place(e)
	}
	return order
}

func (s store) Event(ctx context.Context, id uuid.UUID) (core.Event, error) {
	return scanEvent(s.q.QueryRowContext(ctx, selectEvents+`WHERE id = ?`, id))
}

func (s store) EventsAfter(ctx context.Context, userID uuid.UUID, seq int64, limit int) ([]core.Event, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+`WHERE user_id = ? AND seq > ? ORDER BY seq LIMIT ?`,
		userID, seq, limit)
	return scanAll(rows, err, scanNumbered)
}

// numberedEvents selects events with their numbers and the rest that is kept
// beside them, for scanNumbered. It is apart from selectEvents, which the
// migration to version 8 uses, before there was any of it.
const numberedEvents = `SELECT ` + eventColumns + `, seq, receipt, account_id, merged FROM events `

func scanNumbered(r row) (core.Event, error) {
	var number sql.NullInt64
	var receipt sql.NullString
	var account uuid.UUID
	var merged bool
	event, err := scanEvent(r, &number, &receipt, &account, &merged)
	event.Seq, event.Receipt, event.Account, event.Merged = number.Int64, receipt.String, account, merged
	return event, err
}

func (s store) Receipt(ctx context.Context, userID uuid.UUID, seq int64) (receipt string, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT receipt FROM events WHERE user_id = ? AND seq = ?`, userID, seq).Scan(&receipt)
	return receipt, notFound(err)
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

const eventColumns = `id, user_id, parent_id, actor, kind, source, subject_type, subject_id, payload, created_at`

const selectEvents = `SELECT ` + eventColumns + ` FROM events `

// ofText is the condition for the events that are the revisions of a note.
const ofText = `WHERE user_id = ? AND subject_type = 'note' AND subject_id = ? AND kind IN ('note.created', 'note.edited') `

// scanEvent reads the eventColumns, and into more what a query selects after
// them.
func scanEvent(r row, more ...any) (core.Event, error) {
	var event core.Event
	var actor, payload string
	err := r.Scan(append([]any{&event.ID, &event.UserID, &event.ParentID, &actor, &event.Kind, textColumn{&event.Source},
		&event.SubjectType, &event.SubjectID, &payload, timeColumn{&event.CreatedAt}}, more...)...)
	if err != nil {
		return core.Event{}, notFound(err)
	}
	if err := errors.Join(json.Unmarshal([]byte(actor), &event.Actor), json.Unmarshal([]byte(payload), &event.Payload)); err != nil {
		return core.Event{}, fmt.Errorf("event %s: %w", event.ID, err)
	}
	return event, nil
}

func scanRevision(r row) (core.Revision, error) {
	event, err := scanNumbered(r)
	return event.Revision(), err
}

func (s store) Revisions(ctx context.Context, userID, noteID uuid.UUID) ([]core.Revision, error) {
	rows, err := s.q.QueryContext(ctx, numberedEvents+ofText+`ORDER BY json_extract(payload, '$.revision') DESC`, userID, noteID)
	return scanAll(rows, err, scanRevision)
}

func (s store) Revision(ctx context.Context, userID, noteID uuid.UUID, number int) (core.Revision, error) {
	return scanRevision(s.q.QueryRowContext(ctx, numberedEvents+ofText+`AND json_extract(payload, '$.revision') = ?`, userID, noteID, number))
}

func (s store) TextEventID(ctx context.Context, userID, noteID uuid.UUID, number int) (id uuid.UUID, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT id FROM events `+ofText+`AND json_extract(payload, '$.revision') = ?`, userID, noteID, number).Scan(&id)
	return id, notFound(err)
}

func (s store) ReadCounts(ctx context.Context, userID, noteID uuid.UUID) ([]core.ReadCount, error) {
	rows, err := s.q.QueryContext(ctx, `
		SELECT json_extract(actor, '$.type') AS type,
			COALESCE(json_extract(actor, '$.id'), '') AS name,
			account_id,
			COUNT(*) AS count, MAX(created_at)
		FROM events WHERE user_id = ? AND subject_type = 'note' AND subject_id = ? AND kind = 'note.read'
		GROUP BY type, name, account_id ORDER BY type != 'user', count DESC, type, name, account_id`, userID, noteID)
	return scanAll(rows, err, func(r row) (c core.ReadCount, err error) {
		err = r.Scan(&c.Actor.Type, &c.Actor.ID, &c.Account, &c.Count, timeColumn{&c.LastAt})
		return c, err
	})
}

// UnreadNotes goes by the order in which the texts of a note were recorded,
// which is that of its revisions. What a person has written on the page without
// a change of somebody else in it, they have seen.
func (s store) UnreadNotes(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.q.QueryContext(ctx, `
		WITH visible AS (
			SELECT id, user_id AS owner FROM notes WHERE `+visibleTo+` AND trashed_at IS NULL
				-- Most are read to the last text, and are left out at once.
				AND NOT EXISTS (SELECT 1 FROM events
					WHERE events.user_id = notes.user_id AND subject_type = 'note' AND subject_id = notes.id AND kind = 'note.read'
						AND json_extract(payload, '$.text_event_id') = notes.text_event_id
						AND json_extract(actor, '$.type') = 'user' AND json_extract(actor, '$.id') = ?1)
		), reads AS (
			SELECT json_extract(payload, '$.text_event_id') AS text_id
			FROM visible CROSS JOIN events ON user_id = owner AND subject_type = 'note' AND subject_id = visible.id
			WHERE kind = 'note.read' AND json_extract(actor, '$.type') = 'user' AND json_extract(actor, '$.id') = ?1
		), texts AS (
			SELECT visible.id AS note_id, events.id, events.rowid AS place, created_at, merged,
				CASE json_extract(actor, '$.type') WHEN 'user' THEN json_extract(actor, '$.id') ELSE COALESCE(account_id, owner) END != ?1 AS of_another,
				COALESCE(source, '') IN ('cli', 'api') AS of_program
			FROM visible CROSS JOIN events ON user_id = owner AND subject_type = 'note' AND subject_id = visible.id
			WHERE kind IN ('note.created', 'note.edited')
		), seen AS (
			SELECT note_id, MAX(place) AS place FROM texts
			WHERE id IN (SELECT text_id FROM reads) OR NOT (of_another OR of_program OR merged)
			GROUP BY note_id
		)
		SELECT DISTINCT note_id FROM texts LEFT JOIN seen USING (note_id)
		WHERE texts.place > COALESCE(seen.place, 0) AND (of_another OR of_program AND created_at > (
			SELECT MIN(created_at) FROM events
			WHERE user_id = ?1 AND kind = 'note.read' AND json_extract(actor, '$.type') = 'user' AND json_extract(actor, '$.id') = ?1
		))`, userID)
	return scanAll(rows, err, func(r row) (id uuid.UUID, err error) {
		err = r.Scan(&id)
		return id, err
	})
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
