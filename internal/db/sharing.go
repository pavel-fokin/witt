package db

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

func (s store) Members(ctx context.Context, userID uuid.UUID) ([]core.Member, error) {
	// CROSS JOIN, to start from the few members and not from all the notes.
	rows, err := s.q.QueryContext(ctx, `
		SELECT note_id, owners.id, LTRIM(owners.username, '`+personMark+`'), users.id, LTRIM(users.username, '`+personMark+`') FROM members
		CROSS JOIN notes ON notes.id = note_id JOIN users AS owners ON owners.id = notes.user_id JOIN users ON users.id = members.user_id
		WHERE ended_at IS NULL AND (notes.user_id = ?1 OR note_id IN `+sharedWith+`)
		ORDER BY joined_at, users.username`, userID)
	return scanAll(rows, err, func(r row) (m core.Member, err error) {
		err = r.Scan(&m.NoteID, &m.OwnerID, &m.Owner, &m.UserID, &m.Username)
		return m, err
	})
}

func (s store) IsMember(ctx context.Context, noteID, userID uuid.UUID) (is bool, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE note_id = ? AND user_id = ? AND ended_at IS NULL)`, noteID, userID).Scan(&is)
	return is, err
}

func (s store) AddMember(ctx context.Context, noteID uuid.UUID, shortID string, userID uuid.UUID, at time.Time) error {
	_, err := s.q.ExecContext(ctx, `INSERT INTO members (note_id, user_id, short_id, joined_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (note_id, user_id) DO UPDATE SET joined_at = excluded.joined_at, ended_at = NULL`,
		noteID, userID, shortID, formatTime(at))
	return err
}

func (s store) RemoveMember(ctx context.Context, noteID, userID uuid.UUID, at time.Time) error {
	result, err := s.q.ExecContext(ctx, `UPDATE members SET ended_at = ? WHERE note_id = ? AND user_id = ? AND ended_at IS NULL`,
		formatTime(at), noteID, userID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) LeaveNote(ctx context.Context, noteID, userID uuid.UUID) error {
	result, err := s.q.ExecContext(ctx, `DELETE FROM members WHERE note_id = ? AND user_id = ? AND ended_at IS NULL`, noteID, userID)
	return changedRow(result, err, core.ErrNotFound)
}

func (s store) EndSharing(ctx context.Context, noteID uuid.UUID, at time.Time) error {
	_, err := s.q.ExecContext(ctx, `UPDATE members SET ended_at = ? WHERE note_id = ? AND ended_at IS NULL`, formatTime(at), noteID)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `DELETE FROM invitations WHERE note_id = ?`, noteID)
	return err
}

func (s store) EndSharingOf(ctx context.Context, userID uuid.UUID, at time.Time) error {
	const ofUser = `note_id IN (SELECT id FROM notes WHERE user_id = ?)`
	if _, err := s.q.ExecContext(ctx, `UPDATE members SET ended_at = ? WHERE ended_at IS NULL AND `+ofUser, formatTime(at), userID); err != nil {
		return err
	}
	_, err := s.q.ExecContext(ctx, `DELETE FROM invitations WHERE `+ofUser, userID)
	return err
}

// Restored ends the sharing of all notes, once for each text in when: that says
// when the database was put back from a copy, in which notes can be shared with
// people who no longer have them. It reports whether it did.
func (d *DB) Restored(ctx context.Context, when string) (ended bool, err error) {
	err = d.inTx(ctx, func(s store) error {
		result, err := s.q.ExecContext(ctx, `UPDATE installation SET restored = ?1 WHERE restored IS NOT ?1`, when)
		if err != nil {
			return err
		}
		if rows, err := result.RowsAffected(); err != nil || rows == 0 {
			return err
		}
		ended = true
		if _, err := s.q.ExecContext(ctx, `UPDATE members SET ended_at = ? WHERE ended_at IS NULL`, formatTime(time.Now())); err != nil {
			return err
		}
		return s.exec(ctx, `DELETE FROM invitations`)
	})
	return ended, err
}

func (s store) WasShared(ctx context.Context, userID uuid.UUID, shortID string) (was bool, err error) {
	err = s.q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE user_id = ? AND short_id = ? AND ended_at IS NOT NULL)`,
		userID, shortID).Scan(&was)
	return was, err
}

func (s store) AddInvitation(ctx context.Context, invitation core.Invitation, token string) error {
	var hash []byte
	if token != "" {
		hash = HashToken(token)
	}
	if _, err := s.q.ExecContext(ctx, `DELETE FROM invitations WHERE expires_at <= ?`, formatTime(invitation.CreatedAt)); err != nil {
		return err
	}
	_, err := s.q.ExecContext(ctx, `INSERT INTO invitations (id, note_id, user_id, token_hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		invitation.ID, invitation.NoteID, nullableID(invitation.UserID), hash, formatTime(invitation.CreatedAt), optionalTime(invitation.ExpiresAt))
	return err
}

const selectInvitations = `SELECT invitations.id, note_id, user_id, username, invitations.created_at, expires_at
	FROM invitations LEFT JOIN users ON users.id = user_id WHERE (expires_at IS NULL OR expires_at > ?1) AND `

func scanInvitation(r row) (i core.Invitation, err error) {
	err = r.Scan(&i.ID, &i.NoteID, &i.UserID, textColumn{&i.Username}, timeColumn{&i.CreatedAt}, optionalTimeColumn{&i.ExpiresAt})
	return i, notFound(err)
}

func (s store) InvitationsTo(ctx context.Context, noteID uuid.UUID, now time.Time) ([]core.Invitation, error) {
	rows, err := s.q.QueryContext(ctx, selectInvitations+`note_id = ?2 ORDER BY invitations.created_at, invitations.id`, formatTime(now), noteID)
	return scanAll(rows, err, scanInvitation)
}

func (s store) InvitationsFor(ctx context.Context, userID uuid.UUID, now time.Time) ([]core.Invitation, error) {
	rows, err := s.q.QueryContext(ctx, selectInvitations+`user_id = ?2 ORDER BY invitations.created_at DESC, invitations.id DESC`, formatTime(now), userID)
	return scanAll(rows, err, scanInvitation)
}

func (s store) InvitationOf(ctx context.Context, token string, now time.Time) (core.Invitation, error) {
	return scanInvitation(s.q.QueryRowContext(ctx, selectInvitations+`token_hash = ?2`, formatTime(now), HashToken(token)))
}

func (s store) DeleteInvitation(ctx context.Context, noteID, id uuid.UUID) error {
	result, err := s.q.ExecContext(ctx, `DELETE FROM invitations WHERE note_id = ? AND id = ?`, noteID, id)
	return changedRow(result, err, core.ErrNotFound)
}
