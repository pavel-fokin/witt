package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func stub(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return NewClient(Remote{ts.URL + "/", "tok"}, nil)
}

func TestRequests(t *testing.T) {
	account := uuid.New()
	c := stub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" || r.Header.Get("Authorization") != "Bearer tok" || r.Header.Get("Origin") != "" {
			t.Errorf("request %s %s %v", r.Method, r.URL, r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == "GET" && r.URL.RawQuery == "after=7&receipt=a+b&user="+account.String():
			w.Write([]byte(`{"userId":"` + account.String() + `","events":[{"id":"x"}],"more":true}`))
		case r.Method == "POST" && r.Header.Get("Content-Type") == "application/json" &&
			string(body) == `{"userId":"`+account.String()+`","events":[{"id":"y"}]}`:
			w.Write([]byte(`{"results":[{"id":"y","status":"invalid","error":"why"}]}`))
		default:
			t.Errorf("request %s %s %s", r.Method, r.URL, body)
		}
	})
	page, err := c.Events(t.Context(), account, 7, "a b")
	if err != nil || page.UserID != account || len(page.Events) != 1 || string(page.Events[0]) != `{"id":"x"}` || !page.More {
		t.Errorf("page = %+v, %v", page, err)
	}
	results, err := c.Give(t.Context(), account, []json.RawMessage{json.RawMessage(`{"id":"y"}`)}, nil)
	if err != nil || len(results) != 1 || results[0] != (Result{"y", "invalid", "why"}) {
		t.Errorf("results = %+v, %v", results, err)
	}
}

func TestErrors(t *testing.T) {
	c := stub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"error":"no such event"}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"error":"another account"}`))
	})
	_, err := c.Events(t.Context(), uuid.New(), 1, "r")
	if !errors.Is(err, ErrPutBack) || !strings.Contains(err.Error(), "409: no such event") {
		t.Errorf("409: err = %v", err)
	}
	_, err = c.Give(t.Context(), uuid.New(), nil, nil)
	if err == nil || errors.Is(err, ErrPutBack) || !strings.Contains(err.Error(), "403: another account") {
		t.Errorf("403: err = %v", err)
	}
}

func TestCancel(t *testing.T) {
	release := make(chan struct{})
	c := stub(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Events(ctx, uuid.New(), 0, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}
