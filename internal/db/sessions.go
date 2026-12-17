package db

import (
	"context"
	"time"
)

// sessionsSchema is for version 3, which had no sessions. schema.sql has the
// table as it is now.
const sessionsSchema = `
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    expires_at TEXT NOT NULL
) STRICT;`

// CreateSession stores a session and removes expired ones in the same transaction.
func (d *DB) CreateSession(ctx context.Context, tokenHash []byte, now, expiresAt time.Time) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now)); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO sessions (token_hash, expires_at) VALUES (?, ?)`,
			tokenHash, formatTime(expiresAt))
		return err
	})
}

// HasSession reports whether the token identifies an unexpired session.
func (d *DB) HasSession(ctx context.Context, tokenHash []byte, now time.Time) (bool, error) {
	var found bool
	err := d.conn.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM sessions WHERE token_hash = ? AND expires_at > ?
	)`, tokenHash, formatTime(now)).Scan(&found)
	return found, err
}
