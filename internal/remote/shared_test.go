package remote

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/archive"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

// account is a person on the hosted witt, with a witt of their own that syncs.
type account struct {
	*witt
	there *app.App // what the person does on the page of the server
	name  string
}

func (h *hosted) account(name string) *account {
	h.t.Helper()
	user, err := h.app.SignUp(h.t.Context(), name, "a password of "+name+" here", false)
	h.must(err)
	token := strings.Repeat(name, 10)
	h.must(h.db.ReplaceTokens(h.t.Context(), user.ID, db.ScopeSync, db.HashToken(token), time.Now()))
	local := newWitt(h.t, core.SourceCLI)
	local.token = token
	return &account{local, h.app.ForUser(user).WithSource(core.SourceWeb), name}
}

// share shares a note of the one with the other, on the server.
func (h *hosted) share(owner, other *account, id string) {
	h.t.Helper()
	invitation, err := owner.there.Invite(h.t.Context(), id, other.name)
	h.must(err)
	_, err = other.there.AcceptInvitation(h.t.Context(), invitation.ID)
	h.must(err)
}

// pair is a server with anna and ben, whose witts have a note that she shares.
func pair(t *testing.T) (server *hosted, anna, ben *account, id string) {
	t.Helper()
	server = newHosted(t)
	anna, ben = server.account("anna"), server.account("ben")
	id = anna.create("Shopping\n\n- [ ] milk")
	anna.sync(server)
	server.share(anna, ben, id)
	noWarnings(t, ben.sync(server))
	noWarnings(t, anna.sync(server))
	return server, anna, ben, id
}

// eventsOf returns the events of a shared note as a witt has them.
func (w *witt) eventsOf(id string) string {
	w.t.Helper()
	note, err := w.app.Read(w.t.Context(), id)
	w.must(err)
	events, err := w.db.NoteEvents(w.t.Context(), note.UserID, note.ID)
	w.must(err)
	slices.SortFunc(events, func(x, y core.Event) int { return strings.Compare(x.ID.String(), y.ID.String()) })
	return fmt.Sprintf("%+v\n%+v", note, events)
}

// agree fails if the witts of the accounts do not have the note as the server
// has it.
func (h *hosted) agree(id string, accounts ...*account) {
	h.t.Helper()
	for _, a := range accounts {
		on := &witt{t: h.t, db: h.db, app: a.there}
		if want, got := on.eventsOf(id), a.eventsOf(id); got != want {
			h.t.Fatalf("the witt of %s and the server differ:\n%s\nand\n%s", a.name, got, want)
		}
	}
}

func (a *account) text(id string) string {
	a.t.Helper()
	note, err := a.app.Read(a.t.Context(), id)
	a.must(err)
	return note.Content
}

func (a *account) ids() []string {
	a.t.Helper()
	found, err := a.app.Search(a.t.Context(), "", nil)
	a.must(err)
	var ids []string
	for _, f := range found {
		ids = append(ids, f.ShortID)
	}
	slices.Sort(ids)
	return ids
}

func TestASharedNoteIsInTheWittsOfBoth(t *testing.T) {
	server, anna, ben, id := pair(t)
	server.agree(id, anna, ben)

	claude := core.Actor{Type: core.ActorAgent, ID: "claude-code"}
	_, err := ben.app.WithActor(claude).Patch(t.Context(), id, app.Base{}, []core.Edit{{Op: "append", Text: new("- [ ] bread")}}, "asked")
	ben.must(err)
	ben.must(ben.app.WithActor(claude).RecordRead(t.Context(), id, 2))
	_, err = ben.app.WithSource(core.SourceWeb).Merge(t.Context(), id, "x", "Shopping\n\n- [x] milk\n- [ ] bread", true, "")
	ben.must(err)
	noWarnings(t, ben.sync(server))
	noWarnings(t, anna.sync(server))
	server.agree(id, anna, ben)

	history, err := anna.app.History(t.Context(), id)
	anna.must(err)
	var authors []string
	for _, r := range history {
		authors = append(authors, r.Actor.Type+" "+r.Actor.ID+" "+r.Person)
	}
	if want := []string{"user ben ", "agent claude-code ben", "unknown  "}; !slices.Equal(authors, want) {
		t.Errorf("authors for anna = %q, want %q", authors, want)
	}
	history, err = ben.app.History(t.Context(), id)
	ben.must(err)
	if last := history[2]; last.Person != "anna" || history[1].Person != "" {
		t.Errorf("authors for ben = %+v", history)
	}
	sharing, _, err := ben.app.SharingOf(t.Context(), id)
	if err != nil || sharing.Owner != "anna" || len(sharing.Members) != 0 {
		t.Errorf("sharing for ben = %+v, %v", sharing, err)
	}
	sharing, _, err = anna.app.SharingOf(t.Context(), id)
	if err != nil || sharing.Owner != "" || !slices.Equal(sharing.Usernames(), []string{"ben"}) {
		t.Errorf("sharing for anna = %+v, %v", sharing, err)
	}
	if unread, err := anna.app.Unread(t.Context()); err != nil || len(unread) != 1 {
		t.Errorf("unread for anna = %v, %v, want the note", unread, err)
	}

	// Ben cannot delete it, and the notes of his own are not hers.
	if err := ben.app.Delete(t.Context(), id, time.Now()); err == nil {
		t.Error("ben has deleted the note of anna")
	}
	own := ben.create("his own")
	ben.sync(server)
	anna.sync(server)
	if got := anna.ids(); !slices.Equal(got, []string{id}) {
		t.Errorf("notes of anna = %v, want %s", got, id)
	}
	if exported, err := ben.app.Export(t.Context()); err != nil || len(exported) != 1 || exported[0].Note.ShortID != own {
		t.Errorf("export of ben = %+v, %v, want his own note", exported, err)
	}

	// With nothing new, a sync still only asks once.
	quiet := &line{server: server, token: ben.token}
	warnings, err := Sync(t.Context(), ben.app, quiet.client())
	if err != nil || len(warnings) != 0 || len(quiet.requests) != 1 {
		t.Errorf("sync with nothing new = %v, %q, %d requests", err, warnings, len(quiet.requests))
	}
}

func TestBothChangeASharedNoteOffline(t *testing.T) {
	server, anna, ben, id := pair(t)
	anna.write(id, "Shopping\n\n- [x] milk")
	ben.write(id, "Shopping\n\n- [ ] milk\n- [ ] bread")
	noWarnings(t, anna.sync(server))
	if warnings := ben.sync(server); len(warnings) != 1 || !strings.Contains(warnings[0], "both changes") {
		t.Errorf("warnings = %q", warnings)
	}
	noWarnings(t, anna.sync(server))
	server.agree(id, anna, ben)
	if got := anna.text(id); got != "Shopping\n\n- [x] milk\n- [ ] bread" {
		t.Errorf("note = %q, want both changes", got)
	}
	if got := len(ben.ids()); got != 1 {
		t.Errorf("%d notes, want no copy", got)
	}
}

func TestASharedNoteIsTakenBack(t *testing.T) {
	for name, take := range map[string]func(anna, ben *account, id string) error{
		"removed": func(anna, ben *account, id string) error { return anna.there.StopSharing(anna.t.Context(), id) },
		"deleted": func(anna, ben *account, id string) error { return anna.there.Delete(anna.t.Context(), id, time.Now()) },
		"has left": func(anna, ben *account, id string) error {
			_, err := ben.there.Leave(ben.t.Context(), id, false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			server, anna, ben, id := pair(t)
			ben.write(id, "not sent yet")
			server.must(take(anna, ben, id))
			warnings := ben.sync(server)
			ids := ben.ids()
			if len(ids) != 1 || ids[0] == id || ben.text(ids[0]) != "not sent yet" {
				t.Fatalf("notes of ben = %v, want one of his own with what was not sent", ids)
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0], ids[0]) || !strings.Contains(warnings[0], "no longer shared") {
				t.Errorf("warnings = %q", warnings)
			}
			if _, err := ben.app.Read(t.Context(), id); err == nil || !strings.Contains(err.Error(), "no longer shared with you") {
				t.Errorf("read = %v", err)
			}
			noWarnings(t, anna.sync(server))
			if sharing, err := anna.app.Shared(t.Context()); err != nil || len(sharing) != 0 {
				t.Errorf("sharing for anna = %v, %v, want none", sharing, err)
			}
			noWarnings(t, ben.sync(server))

			// Shared again, with the trash in its history.
			if name == "deleted" {
				_, err := anna.there.Restore(t.Context(), id)
				server.must(err)
			}
			server.share(anna, ben, id)
			noWarnings(t, ben.sync(server))
			anna.sync(server)
			server.agree(id, anna, ben)
		})
	}
}

func TestASharedNoteWithTheIDOfOneHere(t *testing.T) {
	server := newHosted(t)
	anna, ben := server.account("anna"), server.account("ben")
	id := anna.create("hers")
	anna.sync(server)
	ben.sync(server)
	ben.must(ben.createWithID(id, "his"))
	server.share(anna, ben, id)
	if warnings := ben.sync(server); len(warnings) != 1 || !strings.Contains(warnings[0], "another note on the server has the id "+id) {
		t.Errorf("warnings = %q", warnings)
	}
	server.agree(id, ben)
	if got := ben.text(id); got != "hers" || len(ben.ids()) != 2 {
		t.Errorf("note = %q of %d", got, len(ben.ids()))
	}
	noWarnings(t, ben.sync(server))
}

// A member gives the server only what a member can do.
func TestAMemberCannotSendWhatIsNotTheirs(t *testing.T) {
	server, anna, ben, id := pair(t)
	note, err := ben.app.Read(t.Context(), id)
	ben.must(err)
	stranger := server.account("carl")
	text := func(actor core.Actor) core.Event {
		changed := note
		changed.Rebase(note.Content, "changed", time.Now().UTC().Truncate(time.Millisecond))
		return note.TextEvent(changed.Snapshot("", actor, core.SourceWeb, changed.UpdatedAt))
	}
	person := func(a *account) core.Actor {
		user, err := a.there.User(t.Context())
		a.must(err)
		return core.Actor{Type: core.ActorUser, ID: user.ID.String()}
	}
	for name, c := range map[string]struct {
		by     *account
		event  core.Event
		status string
	}{
		"deletes":        {ben, note.TrashEvent(core.NoteDeleted, person(ben), core.SourceWeb, note.UpdatedAt), "invalid"},
		"as the owner":   {ben, text(person(anna)), "invalid"},
		"a stranger":     {stranger, text(person(stranger)), "stale"},
		"reads":          {ben, note.ReadEvent(note.TextEventID, person(ben), core.SourceWeb, note.UpdatedAt), "accepted"},
		"edits, himself": {ben, text(person(ben)), "accepted"},
	} {
		data, err := core.EncodeEvent(c.event)
		server.must(err)
		user, err := c.by.there.User(t.Context())
		server.must(err)
		l := &line{server: server, token: c.by.token}
		// What the request says of the account does not count.
		results, err := l.client().Give(t.Context(), user.ID, []json.RawMessage{data}, map[uuid.UUID]core.Beside{c.event.ID: {Account: note.UserID}})
		if err != nil || results[0].Status != c.status {
			t.Errorf("%s: %+v, %v, want %s", name, results, err, c.status)
		}
	}
	// Nor does a view with the id of the note go to its owner.
	view := core.Event{ID: uuid.Must(uuid.NewV7()), Actor: person(ben), Kind: core.ViewSaved, Source: core.SourceWeb, SubjectType: core.SubjectView,
		SubjectID: note.ID, Payload: core.Payload{Name: "of ben", Tags: "home"}, CreatedAt: note.UpdatedAt}
	server.must(ben.there.Accept(t.Context(), view))
	if views, err := anna.there.Views(t.Context()); err != nil || len(views) != 0 {
		t.Errorf("views of anna = %v, %v, want none", views, err)
	}

	anna.sync(server)
	history, err := anna.app.History(t.Context(), id)
	if err != nil || len(history) != 2 || history[0].Actor.ID != "ben" {
		t.Errorf("history = %+v, %v, want one edit of ben", history, err)
	}
	l := &line{server: server, token: stranger.token}
	if _, err := l.client().NoteEvents(t.Context(), note.ID, 0, ""); !errors.Is(err, errGone) {
		t.Errorf("events for a stranger: %v, want none", err)
	}
	// A receipt tells nothing of a note that it is not from.
	private := anna.create("private")
	anna.sync(server)
	mark, err := ben.app.NoteMark(t.Context(), note.ID)
	ben.must(err)
	secret, err := anna.app.Read(t.Context(), private)
	anna.must(err)
	l = &line{server: server, token: ben.token}
	for name, noteID := range map[string]uuid.UUID{"her own": secret.ID, "none": uuid.New()} {
		if _, err := l.client().NoteEvents(t.Context(), noteID, mark.Seq, mark.Receipt); !errors.Is(err, ErrPutBack) {
			t.Errorf("events of %s: %v", name, err)
		}
	}
}

func TestServerPutBackWithASharedNote(t *testing.T) {
	server, anna, ben, id := pair(t)
	backup := server.backup()
	anna.write(id, "Shopping\n\n- [x] milk")
	anna.sync(server)
	ben.sync(server)
	ben.write(id, "Shopping\n\n- [x] milk\n- [ ] bread")
	server.putBack(backup)

	// What ben has follows what the server has lost, so his text is kept apart.
	warnings := ben.sync(server)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "put back") || len(ben.ids()) != 2 {
		t.Errorf("warnings = %q, notes = %v", warnings, ben.ids())
	}
	anna.there, ben.there = server.app.ForUser(userOf(server, "anna")), server.app.ForUser(userOf(server, "ben"))
	// She gives back what was lost, and says anew who has the note.
	if warnings := anna.sync(server); len(warnings) != 1 || !strings.Contains(warnings[0], "no longer shared with anyone") {
		t.Errorf("warnings = %q", warnings)
	}
	server.share(anna, ben, id)
	noWarnings(t, anna.sync(server))
	noWarnings(t, ben.sync(server))
	server.agree(id, anna, ben)
	if got := ben.text(id); got != "Shopping\n\n- [x] milk" {
		t.Errorf("note = %q, want what anna has", got)
	}
}

// Ben's own edit was taken by the server, and nobody else has got it.
func TestServerPutBackWithoutAnEditOfAMember(t *testing.T) {
	server, _, ben, id := pair(t)
	backup := server.backup()
	ben.write(id, "Shopping\n\n- [ ] bread")
	noWarnings(t, ben.sync(server))
	server.putBack(backup)
	warnings := ben.sync(server)
	ids := slices.DeleteFunc(ben.ids(), func(other string) bool { return other == id })
	if len(warnings) != 1 || len(ids) != 1 || ben.text(ids[0]) != "Shopping\n\n- [ ] bread" {
		t.Errorf("warnings = %q, other notes = %v, want one with the edit", warnings, ids)
	}
}

// back gives the accounts the server as it was at the backup.
func (h *hosted) back(backup string, accounts ...*account) {
	h.t.Helper()
	h.putBack(backup)
	for _, a := range accounts {
		a.there = h.app.ForUser(userOf(h, a.name)).WithSource(core.SourceWeb)
	}
}

// What anna has written for herself must not get to ben by a server that still
// has the note as shared with him.
func TestServerPutBackToWhenANoteWasShared(t *testing.T) {
	stop := func(anna *account, id string) { anna.must(anna.there.StopSharing(anna.t.Context(), id)) }
	for name, c := range map[string]struct {
		before func(server *hosted, anna, ben *account, id string) // the copy
		after  func(server *hosted, anna, ben *account, id string) // and before it is put back
		then   func(server *hosted, anna, ben *account, id string)
	}{
		"with a text since": {after: func(server *hosted, anna, ben *account, id string) {
			stop(anna, id)
			anna.sync(server)
			ben.sync(server)
			anna.write(id, "private")
			anna.sync(server)
		}},
		"which the witt was not told": {after: func(server *hosted, anna, ben *account, id string) {
			stop(anna, id)
			_, err := anna.there.Write(anna.t.Context(), id, app.Base{}, "private", "")
			anna.must(err)
			// The events come, and the next answer does not.
			asked := 0
			l := &line{server: server, token: anna.token, on: func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
				if asked++; asked > 1 {
					return nil, errBroken
				}
				return rewritten(func(page string) string { return strings.Replace(page, `"more":false`, `"more":true`, 1) })(r, pass)
			}}
			if _, err := Sync(anna.t.Context(), anna.app, l.client()); !errors.Is(err, errBroken) {
				anna.t.Fatalf("sync = %v", err)
			}
		}},
		"only invited": {before: func(server *hosted, anna, ben *account, id string) {
			stop(anna, id)
			_, err := anna.there.Invite(anna.t.Context(), id, "ben")
			anna.must(err)
		}, after: func(server *hosted, anna, ben *account, id string) {
			stop(anna, id)
			anna.write(id, "private")
			anna.sync(server)
		}, then: func(server *hosted, anna, ben *account, id string) {
			waiting, err := ben.there.Invitations(anna.t.Context())
			ben.must(err)
			_, err = ben.there.AcceptInvitation(anna.t.Context(), waiting[0].ID)
			ben.must(err)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			server, anna, ben, id := pair(t)
			if c.before != nil {
				c.before(server, anna, ben, id)
			}
			backup := server.backup()
			c.after(server, anna, ben, id)
			server.back(backup, anna, ben)
			if c.then != nil {
				c.then(server, anna, ben, id)
			}
			ben.sync(server)
			// Ben asks between any two requests of anna.
			l := &line{server: server, token: anna.token, on: func(_ *http.Request, pass func() *http.Response) (*http.Response, error) {
				answer := pass()
				if note, err := ben.there.Read(t.Context(), id); err == nil && note.Content == "private" {
					t.Error("ben can read what is private")
				}
				return answer, nil
			}}
			_, err := Sync(t.Context(), anna.app, l.client())
			anna.must(err)
			ben.sync(server)
			if got := ben.ids(); len(got) != 0 {
				t.Errorf("notes of ben = %v, want none", got)
			}
			server.agree(id, anna)
			if got := anna.text(id); got != "private" {
				t.Errorf("note of anna = %q", got)
			}

			// Shared anew, it stays so.
			server.share(anna, ben, id)
			noWarnings(t, anna.sync(server))
			noWarnings(t, ben.sync(server))
			noWarnings(t, anna.sync(server))
			server.agree(id, anna, ben)
		})
	}
}

// Without an event that the server lacks nothing tells that it was put back, so who
// does that says it to the server.
func TestServerSaidToBePutBack(t *testing.T) {
	server, anna, ben, id := pair(t)
	backup := server.backup()
	server.must(anna.there.StopSharing(t.Context(), id))
	anna.sync(server)
	anna.write(id, "private")
	server.back(backup, anna, ben)
	for _, want := range []bool{true, false} {
		if ended, err := server.db.Restored(t.Context(), "2027-01-02"); err != nil || ended != want {
			t.Errorf("restored = %v, %v, want %v", ended, err, want)
		}
	}
	noWarnings(t, anna.sync(server))
	ben.sync(server)
	if _, err := ben.there.Read(t.Context(), id); err == nil || len(ben.ids()) != 0 {
		t.Errorf("ben still has the note: %v", ben.ids())
	}

	// It is said once: what is shared after that stays so when the server starts again.
	server.share(anna, ben, id)
	_, err := server.db.Restored(t.Context(), "2027-01-02")
	server.must(err)
	noWarnings(t, ben.sync(server))
	anna.sync(server)
	server.agree(id, anna, ben)
}

// Carl had an account that the server has lost, and made another.
func TestAnotherPersonWithTheNameOfOneBefore(t *testing.T) {
	server, anna, _, id := pair(t)
	backup := server.backup()
	server.share(anna, server.account("carl"), id)
	noWarnings(t, anna.sync(server))
	server.putBack(backup)
	anna.there = server.app.ForUser(userOf(server, "anna"))
	server.share(anna, server.account("carl"), id)
	noWarnings(t, anna.sync(server))
	sharing, _, err := anna.app.SharingOf(t.Context(), id)
	if err != nil || !slices.Equal(sharing.Usernames(), []string{"ben", "carl"}) {
		t.Errorf("sharing = %+v, %v", sharing, err)
	}
}

func TestAWrongTokenEndsNoSharing(t *testing.T) {
	server, _, ben, id := pair(t)
	ben.create("his own")
	ben.sync(server)
	if _, err := Sync(t.Context(), ben.app, (&line{server: server, token: strings.Repeat("anna", 10)}).client()); !errors.Is(err, app.ErrOtherAccount) {
		t.Errorf("sync = %v", err)
	}
	if _, err := ben.there.Read(t.Context(), id); err != nil {
		t.Errorf("read = %v, want the note still shared", err)
	}
}

// The next event of the owner gets the number of the edit that was lost, which is
// of another note.
func TestServerPutBackWithTwoSharedNotes(t *testing.T) {
	server, anna, ben, id := pair(t)
	other := anna.create("Flat")
	anna.sync(server)
	server.share(anna, ben, other)
	ben.sync(server)
	backup := server.backup()
	ben.write(other, "Flat\n\nprice 100")
	noWarnings(t, ben.sync(server))
	server.back(backup, anna, ben)
	_, err := anna.there.Write(t.Context(), id, app.Base{}, "Shopping\n\nbread", "")
	anna.must(err)
	if warnings := ben.sync(server); len(warnings) != 1 || len(ben.ids()) != 3 {
		t.Errorf("warnings = %q, notes = %v, want one more with the edit", warnings, ben.ids())
	}
	server.agree(id, ben)
	server.agree(other, ben)
}

// What a member did in a note is nowhere but in their witt.
func TestServerPutBackToBeforeANoteWasShared(t *testing.T) {
	server := newHosted(t)
	anna, ben := server.account("anna"), server.account("ben")
	id := anna.create("Shopping")
	anna.sync(server)
	backup := server.backup()
	server.share(anna, ben, id)
	ben.sync(server)
	ben.write(id, "Shopping\n\nbread")
	noWarnings(t, ben.sync(server))
	server.back(backup, anna, ben)
	warnings := ben.sync(server)
	if ids := ben.ids(); len(warnings) != 1 || len(ids) != 1 || ben.text(ids[0]) != "Shopping\n\nbread" {
		t.Errorf("warnings = %q, notes = %v, want one with the edit", warnings, ids)
	}
}

// The server has gone on, with another event under the number of ben's edit.
func TestServerPutBackAndGoneOnWithoutAnEditOfAMember(t *testing.T) {
	server, anna, ben, id := pair(t)
	backup := server.backup()
	ben.write(id, "Shopping\n\nbread")
	ben.must(ben.app.WithSource(core.SourceWeb).RecordRead(t.Context(), id, 2))
	noWarnings(t, ben.sync(server))
	server.back(backup, anna, ben)
	server.must(anna.there.RecordRead(t.Context(), id, 1))
	warnings := ben.sync(server)
	ids := slices.DeleteFunc(ben.ids(), func(other string) bool { return other == id })
	if len(warnings) != 1 || len(ids) != 1 || ben.text(ids[0]) != "Shopping\n\nbread" {
		t.Errorf("warnings = %q, other notes = %v, want one with the edit", warnings, ids)
	}
	server.agree(id, ben)
}

func TestANoteTakesTheIDOfOneNoLongerShared(t *testing.T) {
	server, anna, ben, id := pair(t)
	ben.write(id, "not sent yet")
	server.must(anna.there.StopSharing(t.Context(), id))
	on := &witt{t: t, db: server.db, app: ben.there}
	server.must(on.createWithID(id, "his"))
	if warnings := ben.sync(server); len(warnings) != 1 || !strings.Contains(warnings[0], "no longer") {
		t.Errorf("warnings = %q", warnings)
	}
	if got := ben.text(id); got != "his" || len(ben.ids()) != 2 {
		t.Errorf("note = %q of %v, want his and what was not sent", got, ben.ids())
	}
	noWarnings(t, ben.sync(server))
	server.agree(id, ben)
}

// Another sync has taken a note that was shared after this one asked.
func TestAnOldListOfSharedNotesTakesNothingAway(t *testing.T) {
	server := newHosted(t)
	anna, ben := server.account("anna"), server.account("ben")
	id := anna.create("Shopping")
	anna.sync(server)
	ben.sync(server)
	asked := false
	l := &line{server: server, token: ben.token, on: func(_ *http.Request, pass func() *http.Response) (*http.Response, error) {
		answer := pass()
		if !asked {
			asked = true
			server.share(anna, ben, id)
			ben.sync(server)
			ben.write(id, "Shopping\n\nmilk")
		}
		return answer, nil
	}}
	warnings, err := Sync(t.Context(), ben.app, l.client())
	ben.must(err)
	noWarnings(t, warnings)
	if got := ben.ids(); !slices.Equal(got, []string{id}) {
		t.Errorf("notes = %v, want the shared one", got)
	}
	server.agree(id, ben)
}

func TestAnotherAccountLeavesNothing(t *testing.T) {
	server, _, ben, _ := pair(t)
	carl := server.account("carl")
	carl.sync(server)
	carl.token = ben.token
	if _, err := Sync(t.Context(), carl.app, (&line{server: server, token: ben.token}).client()); !errors.Is(err, app.ErrOtherAccount) {
		t.Fatalf("sync = %v", err)
	}
	anna := userOf(server, "anna")
	if name, err := carl.db.Username(t.Context(), anna.ID.String()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("carl knows %q, %v", name, err)
	}
}

// The notes of a person go to another witt without the accounts of the others.
func TestExportOfASharedNoteNamesTheOthers(t *testing.T) {
	server, anna, ben, id := pair(t)
	_, err := ben.there.Write(t.Context(), id, app.Base{}, "by ben", "")
	ben.must(err)
	_, err = ben.app.WithActor(core.Actor{Type: core.ActorAgent, ID: "claude"}).Write(t.Context(), id, app.Base{}, "by his agent", "")
	ben.must(err)
	ben.sync(server)
	anna.sync(server)
	notes, err := anna.app.Export(t.Context())
	anna.must(err)
	var file bytes.Buffer
	anna.must(archive.Write(&file, notes))
	notes, err = archive.Read(bytes.NewReader(file.Bytes()), int64(file.Len()))
	anna.must(err)
	var people []string
	for _, r := range notes[0].Revisions {
		people = append(people, r.Person)
	}
	if want := []string{"", "ben", "ben"}; !slices.Equal(people, want) {
		t.Errorf("people = %q, want %q", people, want)
	}
	other := newWitt(t, core.SourceCLI)
	_, err = other.app.Import(t.Context(), notes)
	other.must(err)
	history, err := other.app.History(t.Context(), id)
	other.must(err)
	if last := history[0]; last.Actor.Type != core.ActorUnknown {
		t.Errorf("author = %+v, want an unknown one", last.Actor)
	}
}

func userOf(h *hosted, name string) core.User {
	user, err := h.db.User(h.t.Context(), name)
	h.must(err)
	return user
}

// A server of before says nothing of sharing: what is here stays.
func TestServerThatKnowsNoSharing(t *testing.T) {
	server, _, ben, id := pair(t)
	l := &line{server: server, token: ben.token, on: rewritten(func(page string) string {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(page), &fields); err != nil {
			t.Fatal(err)
		}
		delete(fields, "shared")
		delete(fields, "people")
		delete(fields, "beside")
		data, _ := json.Marshal(fields)
		return string(data)
	})}
	if warnings, err := Sync(t.Context(), ben.app, l.client()); err != nil || len(warnings) != 0 {
		t.Errorf("sync = %q, %v", warnings, err)
	}
	if got := ben.ids(); !slices.Equal(got, []string{id}) {
		t.Errorf("notes = %v, want the shared one", got)
	}
}

// The witts of two people end with what the server has, whatever each does with
// the notes that they share, and with the sharing.
func TestRandomSharing(t *testing.T) {
	first := *seed
	if first == 0 {
		first = uint64(time.Now().UnixNano())
	}
	t.Logf("run again with -seed=%d -runs=%d", first, *runs)
	for i := range *runs {
		run := first + uint64(i)
		if !t.Run(fmt.Sprintf("seed %d", run), func(t *testing.T) { randomSharing(t, rand.New(rand.NewPCG(run, 1))) }) {
			return
		}
	}
}

func randomSharing(t *testing.T, rng *rand.Rand) {
	server := newHosted(t)
	anna, ben := server.account("anna"), server.account("ben")
	both := []*account{anna, ben}
	anna.sync(server)
	ben.sync(server)
	oneIn := func(n int) bool { return rng.IntN(n) == 0 }
	lines := func() string {
		var all []string
		for range 1 + rng.IntN(5) {
			all = append(all, fmt.Sprintf("line %d", rng.IntN(12)))
		}
		return strings.Join(all, "\n")
	}
	for made := range 60 {
		who := rng.IntN(2)
		one, other := both[who], both[1-who]
		on := one.app
		if oneIn(3) {
			on = one.there
		}
		found, err := on.Search(t.Context(), "", nil)
		server.must(err)
		slices.SortStableFunc(found, func(x, y core.Found) int { return strings.Compare(x.Content, y.Content) })
		kind := rng.IntN(20)
		if len(found) == 0 || kind < 2 {
			_, err := on.Create(t.Context(), lines(), "")
			server.must(err)
			continue
		}
		note := found[rng.IntN(len(found))]
		id := note.ShortID
		switch {
		case kind < 7:
			_, err = on.Write(t.Context(), id, app.Base{}, lines(), fmt.Sprint(made))
		case kind < 9:
			err = on.RecordRead(t.Context(), id, note.Revision)
		case kind < 10:
			err = on.Delete(t.Context(), id, time.Now())
		case kind < 13:
			var invitation core.Invitation
			if invitation, err = one.there.Invite(t.Context(), id, other.name); err == nil {
				_, err = other.there.AcceptInvitation(t.Context(), invitation.ID)
			}
		case kind < 14:
			err = one.there.StopSharing(t.Context(), id)
		case kind < 15:
			_, err = one.there.Leave(t.Context(), id, oneIn(2))
		default:
			l := &line{server: server, token: one.token}
			l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
				if oneIn(8) {
					return nil, errBroken
				}
				if oneIn(4) {
					// The other does something in between, past their witt.
					if theirs, err := other.there.Search(r.Context(), "", nil); err == nil && len(theirs) > 0 {
						_, err = other.there.Write(r.Context(), theirs[0].ShortID, app.Base{}, lines(), "between")
						other.must(err)
					}
				}
				answer := pass()
				if oneIn(8) {
					return nil, errBroken
				}
				return answer, nil
			}
			_, err = Sync(t.Context(), one.app, l.client())
			if errors.Is(err, errBroken) {
				err = nil
			}
		}
		// What a person may not do, or not yet or no longer.
		if _, refused := errors.AsType[core.Error](err); err != nil && !refused {
			t.Fatalf("step %d of %s: %v", made, one.name, err)
		}
	}
	for range 3 {
		for _, one := range both {
			for _, warning := range one.sync(server) {
				if strings.Contains(warning, "does not take") {
					t.Errorf("warning: %s", warning)
				}
			}
		}
	}
	for _, one := range both {
		on := account{witt: &witt{t: t, db: server.db, app: one.there}, there: one.there}
		if want, got := on.ids(), one.ids(); !slices.Equal(got, want) {
			t.Fatalf("notes of %s = %v, want %v as on the server", one.name, got, want)
		}
		for _, id := range one.ids() {
			server.agree(id, one)
		}
		want, err := one.there.Shared(t.Context())
		one.must(err)
		got, err := one.app.Shared(t.Context())
		one.must(err)
		if len(got) != len(want) {
			t.Errorf("shared notes of %s = %v, want %v", one.name, got, want)
		}
		for id, sharing := range want {
			if got[id].Owner != sharing.Owner || !slices.Equal(got[id].Usernames(), sharing.Usernames()) {
				t.Errorf("sharing of %s for %s = %+v, want %+v", id, one.name, got[id], sharing)
			}
		}
		if _, left, err := one.app.Ungiven(t.Context()); err != nil || len(left) != 0 {
			t.Errorf("the witt of %s still has %d events to give, %v", one.name, len(left), err)
		}
	}
}
