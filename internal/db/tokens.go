package db

import (
	"context"
	"crypto/sha256"
	"slices"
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

// The scopes of the tokens: what a token opens. An endpoint names the ones that it
// takes.
const (
	ScopeAPI  = "api"  // the notes, over the API and MCP, for programs
	ScopeSync = "sync" // the exchange of events, for sync
	ScopeMCP  = "mcp"  // the notes over MCP alone, for apps that the person has connected
)

// ConnectionAge is how long an app that the person has connected has access. Its
// token has the scope ScopeMCP; the others work until they are removed.
const ConnectionAge = 90 * 24 * time.Hour

// expired is the condition of a token that no longer works. It takes the result
// of connectedSince.
const expired = `(tokens.scope = '` + ScopeMCP + `' AND tokens.created_at <= ?)`

func connectedSince(now time.Time) string { return formatTime(now.Add(-ConnectionAge)) }

// Token is what is known of a token. One from the environment has only the
// scope and the time.
type Token struct {
	ID        uuid.UUID
	Scope     string
	Name      string // of the agent that has it
	Hint      string // the last characters of the token
	CreatedAt time.Time
	UsedAt    time.Time // about, zero if never
}

// ExpiresAt returns when the token stops working, as expired has it, or the zero
// time if it does not.
func (t Token) ExpiresAt() time.Time {
	if t.Scope != ScopeMCP {
		return time.Time{}
	}
	return t.CreatedAt.Add(ConnectionAge)
}

// ReplaceTokens makes the hash the one token without a name of the user for the
// scope, in one transaction. The same token with the other scope is moved to
// this one.
func (d *DB) ReplaceTokens(ctx context.Context, userID uuid.UUID, scope string, tokenHash []byte, now time.Time) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ? AND scope = ? AND name IS NULL OR token_hash = ?`, userID, scope, tokenHash); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO tokens (token_hash, user_id, created_at, scope) VALUES (?, ?, ?, ?)`,
			tokenHash, userID, formatTime(now), scope)
		return err
	})
}

// DeleteTokens removes the user's tokens of the scope that have no name.
func (d *DB) DeleteTokens(ctx context.Context, userID uuid.UUID, scope string) error {
	_, err := d.conn.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ? AND scope = ? AND name IS NULL`, userID, scope)
	return err
}

// CreateToken adds a token of the user, and removes expired ones in the same
// transaction.
func (d *DB) CreateToken(ctx context.Context, userID uuid.UUID, tokenHash []byte, token Token) error {
	return d.inTx(ctx, func(s store) error {
		if _, err := s.q.ExecContext(ctx, `DELETE FROM tokens WHERE `+expired, connectedSince(token.CreatedAt)); err != nil {
			return err
		}
		_, err := s.q.ExecContext(ctx, `INSERT INTO tokens (token_hash, user_id, created_at, scope, id, name, hint) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			tokenHash, userID, formatTime(token.CreatedAt), token.Scope, token.ID, token.Name, token.Hint)
		return err
	})
}

// Tokens returns the user's tokens, the newest first, without the expired ones and
// the one for sync that the environment gives.
func (d *DB) Tokens(ctx context.Context, userID uuid.UUID, now time.Time) ([]Token, error) {
	rows, err := d.conn.QueryContext(ctx, `SELECT id, scope, name, hint, created_at, used_at FROM tokens
		WHERE user_id = ? AND NOT (scope = ? AND name IS NULL) AND NOT `+expired+` ORDER BY created_at DESC, id DESC`, userID, ScopeSync, connectedSince(now))
	return scanAll(rows, err, func(r row) (t Token, err error) {
		err = r.Scan(&t.ID, &t.Scope, textColumn{&t.Name}, textColumn{&t.Hint}, timeColumn{&t.CreatedAt}, optionalTimeColumn{&t.UsedAt})
		return t, err
	})
}

// DeleteToken removes a token that the user made, or returns core.ErrNotFound.
func (d *DB) DeleteToken(ctx context.Context, userID, id uuid.UUID) error {
	result, err := d.conn.ExecContext(ctx, `DELETE FROM tokens WHERE user_id = ? AND id = ?`, userID, id)
	return changedRow(result, err, core.ErrNotFound)
}

// useInterval is how exact the time of the last use is, so that not every
// request writes.
const useInterval = time.Minute

// useWait is how long a request waits for the database to record the use.
const useWait = 500 * time.Millisecond

// UseToken returns the user that the token belongs to and the name of the token,
// "" if it has none, or core.ErrNotFound if it has none of the scopes or is
// expired. It records the use of one with a name.
func (d *DB) UseToken(ctx context.Context, tokenHash []byte, now time.Time, scopes ...string) (user core.User, name string, err error) {
	var scope string
	var usedAt time.Time
	err = d.conn.QueryRowContext(ctx, `
		SELECT users.id, username, COALESCE(password_hash, ''), users.created_at, scope, name, used_at
		FROM tokens JOIN users ON users.id = user_id WHERE token_hash = ? AND NOT `+expired, tokenHash, connectedSince(now)).
		Scan(&user.ID, &user.Username, &user.PasswordHash, timeColumn{&user.CreatedAt}, &scope, textColumn{&name}, optionalTimeColumn{&usedAt})
	if err != nil {
		return core.User{}, "", notFound(err)
	}
	if !slices.Contains(scopes, scope) {
		return core.User{}, "", core.ErrNotFound
	}
	if name != "" && now.Sub(usedAt) >= useInterval {
		// The token opens the notes whether or not that can be recorded.
		ctx, cancel := context.WithTimeout(ctx, useWait)
		defer cancel()
		_, _ = d.conn.ExecContext(ctx, `UPDATE tokens SET used_at = ? WHERE token_hash = ?`, formatTime(now), tokenHash)
	}
	return user, name, nil
}
