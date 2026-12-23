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
)

// ErrPutBack is returned when the server answers 409: it does not have the
// event with the number and receipt that were asked for.
var ErrPutBack = errors.New("the server does not have the last event taken from it")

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
}

// Result is what the server made of an event that it was given.
type Result struct {
	ID     string `json:"id"`
	Status string `json:"status"` // accepted, stale, taken or invalid
	Error  string `json:"error"`
}

// Events returns a page of the events after the one with the number and the
// receipt, or from the start for number 0. It returns ErrPutBack if the server
// does not have that one.
func (c *Client) Events(ctx context.Context, after int64, receipt string) (page Page, err error) {
	query := url.Values{"after": {strconv.FormatInt(after, 10)}, "receipt": {receipt}}
	err = c.do(ctx, http.MethodGet, "/api/events?"+query.Encode(), nil, &page)
	return page, err
}

// Give sends events to the server, which takes each on its own, and returns
// what it made of them. The account is that of the database they are from.
func (c *Client) Give(ctx context.Context, account uuid.UUID, events []json.RawMessage) ([]Result, error) {
	body := struct {
		UserID uuid.UUID         `json:"userId"`
		Events []json.RawMessage `json:"events"`
	}{account, events}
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
		if res.StatusCode == http.StatusConflict {
			return fmt.Errorf("%w (%s)", ErrPutBack, err)
		}
		return err
	}
	return json.Unmarshal(data, out)
}
