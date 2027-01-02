//go:build darwin

package main

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/remote"
)

const (
	syncEvery   = time.Minute
	syncTimeout = 30 * time.Second
	// lastSyncTimeout is how long quitting may take, as a command of the CLI.
	lastSyncTimeout = 2 * time.Second
)

// syncer keeps the notes the same as those of the remote in home, if there is
// one.
type syncer struct {
	notes  *app.App
	home   string
	report func(ok bool) // gets how each sync went

	saved   chan struct{} // has an item when a note was saved
	pending atomic.Bool   // a saved note was not synced yet
	stop    context.CancelFunc
	stopped context.Context
	running sync.Mutex
}

func newSyncer(notes *app.App, home string) *syncer {
	s := &syncer{notes: notes, home: home, report: func(bool) {}, saved: make(chan struct{}, 1)}
	s.stopped, s.stop = context.WithCancel(context.Background())
	return s
}

// noteSaved asks for a sync soon.
func (s *syncer) noteSaved() {
	s.pending.Store(true)
	select {
	case s.saved <- struct{}{}:
	default:
	}
}

// run syncs now, after every save and every minute, until finish.
func (s *syncer) run() {
	tick := time.NewTicker(syncEvery)
	defer tick.Stop()
	for s.stopped.Err() == nil {
		s.sync(s.stopped, syncTimeout)
		select {
		case <-s.saved:
		case <-tick.C:
		case <-s.stopped.Done():
		}
	}
}

// finish stops run, and syncs what was saved last.
func (s *syncer) finish() {
	s.stop()
	// A sync that this stopped marks its notes as pending before it ends.
	s.running.Lock()
	s.running.Unlock()
	if s.pending.Load() {
		s.sync(context.Background(), lastSyncTimeout)
	}
}

// sync reads the remote every time, so that a new one needs no restart.
func (s *syncer) sync(ctx context.Context, timeout time.Duration) {
	s.running.Lock()
	defer s.running.Unlock()
	r, err := remote.Load(s.home)
	if err != nil {
		log.Print(err)
		s.report(false)
		return
	}
	if r == nil {
		s.report(true)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	s.pending.Store(false)
	warnings, err := remote.Sync(ctx, s.notes, remote.NewClient(*r, nil))
	for _, warning := range warnings {
		log.Print(warning)
	}
	if err != nil {
		s.pending.Store(true)
		if !errors.Is(err, context.Canceled) { // not if finish stopped it
			log.Print(err)
			s.report(false)
		}
		return
	}
	// Most warnings tell of what the sync has settled. With something left, the
	// server does not take it.
	ok := len(warnings) == 0
	if !ok {
		_, left, err := s.notes.Ungiven(ctx)
		ok = err == nil && len(left) == 0
	}
	s.report(ok)
}
