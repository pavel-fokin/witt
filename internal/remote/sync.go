package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// Sync makes the local notes and the server's the same, in one pass and
// without any stored state: it finds where each note agrees on both sides by
// comparing them. The most recently updated notes go first, so a sync that
// runs out of time has carried the newest changes; the next sync goes on with
// the rest.
//
// It returns an error, with the warnings so far, if the server cannot be
// reached or ctx is done; what was synced before that stays synced. A note
// that fails on its own becomes a warning, and the sync goes on. A note that
// moves on either side meanwhile is left to the next sync.
func Sync(ctx context.Context, a *app.App, c *Client) (warnings []string, err error) {
	summaries, err := c.Notes(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync with the server failed: %w", err)
	}
	local, err := a.SearchAll(ctx, "", nil)
	if err != nil {
		return nil, err
	}

	pairs := map[string]*pair{}
	for _, n := range local {
		pairs[n.ShortID] = &pair{id: n.ShortID, local: &n}
	}
	for _, s := range summaries {
		p, ok := pairs[s.ID]
		if !ok {
			p = &pair{id: s.ID}
			pairs[s.ID] = p
		}
		p.server = &s
	}
	order := slices.SortedFunc(maps.Values(pairs), func(x, y *pair) int {
		return cmp.Or(y.updatedAt().Compare(x.updatedAt()), cmp.Compare(x.id, y.id))
	})

	for _, p := range order {
		if ctx.Err() != nil {
			return warnings, stopped(ctx.Err())
		}
		// A warning can come with an error: a conflict copy is made but not
		// yet pushed.
		warning, err := p.sync(ctx, a, c)
		if warning != "" {
			warnings = append(warnings, warning)
		}
		switch {
		case err == nil:
		case ctx.Err() != nil || isNetwork(err):
			return warnings, stopped(err)
		case errors.Is(err, ErrConflict) || isKind(err, core.Conflict):
			// The note moved on one side meanwhile; the next sync takes it.
		default:
			warnings = append(warnings, fmt.Sprintf("note %s was not synced: %v", p.id, err))
		}
	}
	return warnings, nil
}

// pair is one note as each side has it; a side that lacks it has nil.
type pair struct {
	id     string
	local  *core.Note
	server *Summary
}

func (p *pair) updatedAt() time.Time {
	var t time.Time
	if p.local != nil {
		t = p.local.UpdatedAt
	}
	if p.server != nil && p.server.UpdatedAt.After(t) {
		t = p.server.UpdatedAt
	}
	return t
}

// sync brings the note to the same revisions on both sides. It returns a
// warning for the person, or "".
func (p *pair) sync(ctx context.Context, a *app.App, c *Client) (string, error) {
	// The server decides deletion. A deleted note keeps its revisions on the
	// side that has them until it is restored, so none is lost.
	serverDeleted := p.server != nil && !p.server.DeletedAt.IsZero()
	localDeleted := p.local != nil && p.local.Deleted()
	switch {
	case serverDeleted && p.local != nil && !localDeleted:
		return "", thePerson(a).Delete(ctx, p.id, p.server.DeletedAt)
	case serverDeleted, localDeleted && p.server == nil:
		return "", nil
	case localDeleted:
		if _, err := thePerson(a).Restore(ctx, p.id); err != nil {
			return "", err
		}
	}
	if p.server == nil {
		mine, err := localHistory(ctx, a, p.id)
		if err != nil {
			return "", err
		}
		return "", c.Append(ctx, p.id, 0, mine)
	}
	if p.local == nil {
		theirs, err := c.History(ctx, p.id)
		if err != nil {
			return "", err
		}
		_, err = a.Append(ctx, p.id, 0, theirs)
		return "", err
	}

	l, s := p.local.Revision, p.server.Revision
	if l == s && core.ContentHash(p.local.Content) == p.server.Hash {
		return "", nil
	}
	mine, err := localHistory(ctx, a, p.id)
	if err != nil {
		return "", err
	}
	if len(mine) != l {
		return "", nil // the note moved here meanwhile; the next sync takes it
	}
	if l > s && core.ContentHash(mine[s-1].Content) == p.server.Hash {
		// The server has revision s as here: it lacks only the newer ones.
		return "", c.Append(ctx, p.id, s, mine[s:])
	}
	theirs, err := c.History(ctx, p.id)
	if err != nil {
		return "", err
	}
	if l < s && len(theirs) >= s && theirs[l-1].Content == mine[l-1].Content {
		_, err := a.Append(ctx, p.id, l, theirs[l:s])
		return "", err
	}
	return p.resolve(ctx, a, c, mine, theirs)
}

// thePerson returns the App that records what sync copies from the server's
// trash: only the person deletes and restores, and only on the page.
func thePerson(a *app.App) *app.App { return a.WithSource(core.SourceWeb) }

// resolve handles a note whose last common revision differs on the two sides.
// If even revision 1 differs, they are two notes with the same id, and both
// are left as they are. Otherwise the server's revisions replace the local
// ones after the last they share, and the local text goes to a copy.
func (p *pair) resolve(ctx context.Context, a *app.App, c *Client, mine, theirs []core.Revision) (string, error) {
	k := 0
	for k < len(mine) && k < len(theirs) && mine[k].Content == theirs[k].Content {
		k++
	}
	if k == 0 {
		return fmt.Sprintf("note %s is a different note on the server with the same id, so it was skipped", p.id), nil
	}
	if k == len(mine) || k == len(theirs) {
		// One side is all of the other's revisions after all: a side moved
		// since the note list. The next sync copies what is missing.
		return "", nil
	}
	kept, err := a.ResolveConflict(ctx, p.id, k, theirs[k:])
	if err != nil {
		return "", err
	}
	warning := fmt.Sprintf("note %s was changed here and on the server: it now has the server's text, and yours is in note %s", p.id, kept.ShortID)
	copied, err := localHistory(ctx, a, kept.ShortID)
	if err == nil {
		err = c.Append(ctx, kept.ShortID, 0, copied)
	}
	// The copy is safe locally; if the push failed, the next sync pushes it.
	return warning, err
}

// localHistory returns the local revisions of a note, the oldest first.
func localHistory(ctx context.Context, a *app.App, id string) ([]core.Revision, error) {
	revisions, err := a.History(ctx, id)
	slices.Reverse(revisions)
	return revisions, err
}

// isNetwork reports whether err is the server not answering, rather than an
// answer that refuses one note.
func isNetwork(err error) bool {
	var e *url.Error
	return errors.As(err, &e)
}

func isKind(err error, kind core.Kind) bool {
	var e core.Error
	return errors.As(err, &e) && e.Kind == kind
}

func stopped(err error) error {
	return fmt.Errorf("sync stopped before it was done, the next one goes on: %w", err)
}
