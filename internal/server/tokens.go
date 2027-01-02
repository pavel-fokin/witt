package server

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

// These handlers are for the page: a person makes tokens for the programs that
// act on their notes, and for their computers to sync with. A token gives no access
// to them.

type tokensJSON struct {
	Tokens []tokenJSON `json:"tokens"`
	Server bool        `json:"server"` // whether the environment of the server gives one too
}

type tokenJSON struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Hint      string    `json:"hint"` // the last characters of the token
	CreatedAt string    `json:"createdAt"`
	UsedAt    string    `json:"usedAt,omitempty"`    // about, left out if never
	ExpiresAt string    `json:"expiresAt,omitempty"` // only for an app that the person has connected
	Sync      bool      `json:"sync,omitempty"`      // whether it is for the witt of a computer, which syncs all the notes
}

// newTokenJSON has the token itself, which is only in this answer.
type newTokenJSON struct {
	tokenJSON
	Token string `json:"token"`
}

func toToken(t db.Token) tokenJSON {
	token := tokenJSON{ID: t.ID, Name: t.Name, Hint: t.Hint, CreatedAt: timestamp(t.CreatedAt), Sync: t.Scope == db.ScopeSync}
	if !t.UsedAt.IsZero() {
		token.UsedAt = timestamp(t.UsedAt)
	}
	if at := t.ExpiresAt(); !at.IsZero() {
		token.ExpiresAt = timestamp(at)
	}
	return token
}

func (s *accounts) listTokens(r *http.Request) (int, any, error) {
	user, err := appOf(r).User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	all, err := s.store.Tokens(r.Context(), user.ID, time.Now())
	if err != nil {
		return 0, nil, err
	}
	answer := tokensJSON{Tokens: []tokenJSON{}}
	for _, token := range all {
		if token.Name == "" {
			answer.Server = true
			continue
		}
		answer.Tokens = append(answer.Tokens, toToken(token))
	}
	return http.StatusOK, answer, nil
}

// tokenPrefix tells what a token found somewhere is for.
const tokenPrefix = "witt_"

func (s *accounts) createToken(r *http.Request) (int, any, error) {
	var body struct {
		Name string `json:"name"`
		Sync bool   `json:"sync"`
	}
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if !core.ValidAgentName(body.Name) {
		return 0, nil, core.Errorf(core.Invalid, "A name has 1 to 64 lowercase letters, digits or hyphens.")
	}
	scope := db.ScopeAPI
	if body.Sync {
		if !s.hosted {
			return 0, nil, core.Errorf(core.Invalid, "Only a hosted witt syncs with other computers.")
		}
		scope = db.ScopeSync
	}
	user, err := appOf(r).User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	token, secret, err := s.newToken(r.Context(), user.ID, scope, body.Name)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, newTokenJSON{toToken(token), secret}, nil
}

// newToken makes a token of the user, and returns it with the secret that a
// program sends, which is not stored.
func (s *accounts) newToken(ctx context.Context, userID uuid.UUID, scope, name string) (token db.Token, secret string, err error) {
	secret = tokenPrefix + rand.Text()
	token = db.Token{ID: uuid.Must(uuid.NewV7()), Scope: scope, Name: name, Hint: secret[len(secret)-4:], CreatedAt: time.Now()}
	return token, secret, s.store.CreateToken(ctx, userID, db.HashToken(secret), token)
}

func (s *accounts) revokeToken(r *http.Request) (int, any, error) {
	user, err := appOf(r).User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	err = s.store.DeleteToken(r.Context(), user.ID, uuidOf(r, "id"))
	if errors.Is(err, core.ErrNotFound) {
		return 0, nil, core.Errorf(core.NotFound, "There is no such token. It may be revoked already.")
	}
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}
