package db

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// HashToken is what is stored of a session's or an API token: they are random,
// so a plain hash is enough.
func HashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// ReplaceTokens makes the hash the one token of the user, in one transaction.
func (d *DB) ReplaceTokens(ctx context.Context, userID uuid.UUID, tokenHash []byte, now time.Time) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ?`, userID); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO tokens (token_hash, user_id, created_at) VALUES (?, ?, ?)`,
			tokenHash, userID, formatTime(now))
		return err
	})
}

// DeleteTokens removes all the tokens of the user.
func (d *DB) DeleteTokens(ctx context.Context, userID uuid.UUID) error {
	_, err := d.conn.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ?`, userID)
	return err
}

// TokenUser returns the user that the token belongs to, or core.ErrNotFound.
func (d *DB) TokenUser(ctx context.Context, tokenHash []byte) (core.User, error) {
	return scanUser(d.conn.QueryRowContext(ctx, selectUsers+`
		WHERE id = (SELECT user_id FROM tokens WHERE token_hash = ?)`, tokenHash))
}
