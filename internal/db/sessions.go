package db

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// sessionsSchema is for version 3, which had no sessions. schema.sql has the
// table as it is now.
const sessionsSchema = `
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    expires_at TEXT NOT NULL
) STRICT;`

// CreateSession stores a session of the user and removes expired ones in the
// same transaction.
func (d *DB) CreateSession(ctx context.Context, tokenHash []byte, userID uuid.UUID, now, expiresAt time.Time) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now)); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
			tokenHash, userID, formatTime(expiresAt))
		return err
	})
}

// SessionUser returns the user of the unexpired session that the token
// identifies, or core.ErrNotFound.
func (d *DB) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (core.User, error) {
	return scanUser(d.conn.QueryRowContext(ctx, selectUsers+`
		WHERE id = (SELECT user_id FROM sessions WHERE token_hash = ? AND expires_at > ?)`,
		tokenHash, formatTime(now)))
}

// DeleteSession ends the session. It is not an error if there is none.
func (d *DB) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := d.conn.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}
