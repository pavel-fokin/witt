//go:build darwin

package main

import (
	"net/http"
	"path"
	"sync"
	"time"
)

const (
	// saveStart is how long a page that lost the focus gets to send its edit.
	// It takes a few milliseconds.
	saveStart = 500 * time.Millisecond
	// saveSettle is for the page to get the answer and drop its draft. A draft
	// of a new note left behind would make the note twice.
	saveSettle = 100 * time.Millisecond
	// saveEnd limits the wait for everything.
	saveEnd = 5 * time.Second
)

// saves knows when the pages are writing notes.
type saves struct {
	mu             sync.Mutex
	started, ended int
	changed        chan struct{} // closed when one starts or ends
}

// track counts the writes that next serves, and calls saved after each.
func (s *saves) track(next http.Handler, saved func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || saysRead(r) {
			next.ServeHTTP(w, r)
			return
		}
		s.count(&s.started)
		defer func() {
			saved()
			s.count(&s.ended)
		}()
		next.ServeHTTP(w, r)
	})
}

// saysRead reports whether the page is only saying that a note was read, which
// neither starts a sync nor holds a window that closes.
func saysRead(r *http.Request) bool {
	read, _ := path.Match("/api/notes/*/reads", r.URL.Path)
	return read
}

func (s *saves) count(n *int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*n++
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

func (s *saves) state() (started, ended int, changed <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changed == nil {
		s.changed = make(chan struct{})
	}
	return s.started, s.ended, s.changed
}

// after runs hide, which takes the focus from a page, and returns when the
// page has saved its edit. If no save starts, there was none.
func (s *saves) after(hide func()) {
	before, _, _ := s.state()
	hide()
	start, end := time.After(saveStart), time.After(saveEnd)
	waiting := true
	for {
		started, ended, changed := s.state()
		if started == ended && started > before {
			time.Sleep(saveSettle)
			return
		}
		if started == ended && !waiting {
			return
		}
		select {
		case <-changed:
		case <-start:
			waiting = false
		case <-end:
			return
		}
	}
}
