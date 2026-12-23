package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/pavel-fokin/witt/internal/core"
)

// ErrConflict is returned when the server answers 409: the note moved on
// since the revision the client built on.
var ErrConflict = errors.New("the server's note has changed")

// timeFormat is how the API writes times.
const timeFormat = "2006-01-02T15:04:05.000Z"

// maxAnswer caps what the client reads from one answer.
const maxAnswer = 64 << 20

// Summary is a note in the server's list.
type Summary struct {
	ID        string
	Revision  int
	Hash      string // SHA-256 of the head's content, in lowercase hex
	UpdatedAt time.Time
	DeletedAt time.Time // when the note was deleted, zero for a live note
}

// Client is the API of one witt server.
type Client struct {
	url   string
	token string
	hc    *http.Client
}

// NewClient returns a client for r. A nil hc means http.DefaultClient.
func NewClient(r Remote, hc *http.Client) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{strings.TrimRight(r.URL, "/"), r.Token, hc}
}

type summaryJSON struct {
	ID        string  `json:"id"`
	Revision  int     `json:"revision"`
	Hash      string  `json:"hash"`
	UpdatedAt string  `json:"updatedAt"`
	DeletedAt *string `json:"deletedAt"`
}

type revisionJSON struct {
	Number    int        `json:"number"`
	Content   string     `json:"content"`
	Reason    string     `json:"reason"`
	Source    string     `json:"source"`
	Actor     core.Actor `json:"actor,omitzero"`
	CreatedAt string     `json:"createdAt"`
}

// Notes lists the notes on the server, the deleted ones too.
func (c *Client) Notes(ctx context.Context) ([]Summary, error) {
	var list []summaryJSON
	if err := c.do(ctx, http.MethodGet, "/api/notes?deleted=include", nil, &list); err != nil {
		return nil, err
	}
	notes := make([]Summary, len(list))
	for i, n := range list {
		t, err := time.Parse(timeFormat, n.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("note %s: bad time %q", n.ID, n.UpdatedAt)
		}
		notes[i] = Summary{ID: n.ID, Revision: n.Revision, Hash: n.Hash, UpdatedAt: t}
		if n.DeletedAt != nil {
			if notes[i].DeletedAt, err = time.Parse(timeFormat, *n.DeletedAt); err != nil {
				return nil, fmt.Errorf("note %s: bad time %q", n.ID, *n.DeletedAt)
			}
		}
	}
	return notes, nil
}

// History returns all revisions of a note, oldest first.
func (c *Client) History(ctx context.Context, id string) ([]core.Revision, error) {
	var list []revisionJSON
	if err := c.do(ctx, http.MethodGet, "/api/notes/"+id+"/history", nil, &list); err != nil {
		return nil, err
	}
	revisions := make([]core.Revision, len(list))
	for i, r := range list {
		t, err := time.Parse(timeFormat, r.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("revision %d: bad time %q", r.Number, r.CreatedAt)
		}
		revisions[i] = core.Revision{Number: r.Number, Content: r.Content, Reason: r.Reason, Source: r.Source, Actor: r.Actor, CreatedAt: t}
	}
	return revisions, nil
}

// Append adds revisions to the note on the server, which must be at
// revision after. It returns ErrConflict if it is not.
func (c *Client) Append(ctx context.Context, id string, after int, revisions []core.Revision) error {
	body := struct {
		After     int            `json:"after"`
		Revisions []revisionJSON `json:"revisions"`
	}{after, make([]revisionJSON, len(revisions))}
	for i, r := range revisions {
		body.Revisions[i] = revisionJSON{r.Number, r.Content, r.Reason, r.Source, r.Actor, r.CreatedAt.UTC().Format(timeFormat)}
	}
	return c.do(ctx, http.MethodPost, "/api/notes/"+id+"/revisions", body, nil)
}

// do sends one request. A body is sent as JSON, and an answer is decoded
// into out if out is not nil.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		msg := res.Status
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			msg = fmt.Sprintf("%d: %s", res.StatusCode, e.Error)
		}
		err := fmt.Errorf("server answered %s", msg)
		if res.StatusCode == http.StatusConflict {
			return fmt.Errorf("%w (%s)", ErrConflict, err)
		}
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
