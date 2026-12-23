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

// The scopes of the tokens. Each opens its own endpoints and no others.
const (
	ScopeAPI  = "api"  // the notes, for programs
	ScopeSync = "sync" // the exchange of events, for sync
)

// ReplaceTokens makes the hash the one token of the user for the scope, in one
// transaction. The same token with the other scope is moved to this one.
func (d *DB) ReplaceTokens(ctx context.Context, userID uuid.UUID, scope string, tokenHash []byte, now time.Time) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ? AND scope = ? OR token_hash = ?`, userID, scope, tokenHash); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO tokens (token_hash, user_id, created_at, scope) VALUES (?, ?, ?, ?)`,
			tokenHash, userID, formatTime(now), scope)
		return err
	})
}

// DeleteTokens removes the user's tokens of the scope.
func (d *DB) DeleteTokens(ctx context.Context, userID uuid.UUID, scope string) error {
	_, err := d.conn.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ? AND scope = ?`, userID, scope)
	return err
}

// TokenUser returns the user that the token of the scope belongs to, or
// core.ErrNotFound.
func (d *DB) TokenUser(ctx context.Context, tokenHash []byte, scope string) (core.User, error) {
	return scanUser(d.conn.QueryRowContext(ctx, selectUsers+`
		WHERE id = (SELECT user_id FROM tokens WHERE token_hash = ? AND scope = ?)`, tokenHash, scope))
}
