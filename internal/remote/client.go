package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// ErrPutBack is returned when the server answers 409: it does not have the
// event with the number and receipt that were asked for.
var ErrPutBack = errors.New("the server does not have the last event taken from it")

// errGone is returned when the server answers 404.
var errGone = errors.New("the server does not have this")

// maxAnswer caps what the client reads from one answer.
const maxAnswer = 64 << 20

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

// Page is some of the server's events, in their order.
type Page struct {
	UserID uuid.UUID         `json:"userId"`
	Events []json.RawMessage `json:"events"`
	More   bool              `json:"more"` // whether there are events after these
	// What a server of before does not say: what is kept beside the events, the
	// usernames of the people in the page, and with the last one the shared notes,
	// nil if the server does not know of any sharing.
	Beside map[uuid.UUID]core.Beside `json:"beside,omitempty"`
	People map[uuid.UUID]string      `json:"people,omitempty"`
	Shared []core.SharedNote         `json:"shared,omitzero"`
}

// Result is what the server made of an event that it was given.
type Result struct {
	ID     string `json:"id"`
	Status string `json:"status"` // accepted, stale, taken or invalid
	Error  string `json:"error"`
}

// Events returns a page of the events after the one with the number and the
// receipt, or from the start for number 0. The account is that of the database. It
// returns ErrPutBack if the server does not have that one.
func (c *Client) Events(ctx context.Context, account uuid.UUID, after int64, receipt string) (page Page, err error) {
	return c.page(ctx, "/api/events", url.Values{"user": {account.String()}}, after, receipt)
}

// NoteEvents is Events for one note that is shared with the account. It returns
// errGone if it no longer is.
func (c *Client) NoteEvents(ctx context.Context, noteID uuid.UUID, after int64, receipt string) (page Page, err error) {
	return c.page(ctx, "/api/events/"+noteID.String(), url.Values{}, after, receipt)
}

func (c *Client) page(ctx context.Context, path string, query url.Values, after int64, receipt string) (page Page, err error) {
	query.Set("after", strconv.FormatInt(after, 10))
	query.Set("receipt", receipt)
	err = c.do(ctx, http.MethodGet, path+"?"+query.Encode(), nil, &page)
	return page, err
}

// Give sends events to the server, which takes each on its own, and returns
// what it made of them. The account is that of the database they are from.
func (c *Client) Give(ctx context.Context, account uuid.UUID, events []json.RawMessage, beside map[uuid.UUID]core.Beside) ([]Result, error) {
	body := struct {
		UserID uuid.UUID                 `json:"userId"`
		Events []json.RawMessage         `json:"events"`
		Beside map[uuid.UUID]core.Beside `json:"beside,omitempty"`
	}{account, events, beside}
	var answer struct {
		Results []Result `json:"results"`
	}
	err := c.do(ctx, http.MethodPost, "/api/events", body, &answer)
	return answer.Results, err
}

// do sends one request. A body is sent as JSON, and the answer is decoded
// into out.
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
		switch res.StatusCode {
		case http.StatusConflict:
			return fmt.Errorf("%w (%s)", ErrPutBack, err)
		case http.StatusNotFound:
			return fmt.Errorf("%w (%s)", errGone, err)
		}
		return err
	}
	return json.Unmarshal(data, out)
}
