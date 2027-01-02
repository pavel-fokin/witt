package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const testSyncToken = "0123456789abcdef0123456789abcdef-sync"

var eventAt = time.Date(2026, 12, 16, 10, 15, 30, 120_000_000, time.UTC)

// object is an event as it is sent, to be changed before that.
type object = map[string]any

// syncing is a witt that exchanges events with a hosted server.
type syncing struct {
	*client
	userID  uuid.UUID
	headers []string
}

// syncOf gives the user a sync token and returns a witt that uses it.
func syncOf(c *client, userID uuid.UUID, token string) syncing {
	c.t.Helper()
	if err := c.db.ReplaceTokens(c.t.Context(), userID, db.ScopeSync, db.HashToken(token), time.Now()); err != nil {
		c.t.Fatal(err)
	}
	return syncing{c, userID, []string{"Authorization", "Bearer " + token}}
}

func newSyncing(t *testing.T) syncing {
	t.Helper()
	c := accountsClient(t, Hosted)
	return syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
}

// sent returns an event as another witt sends it.
func sent(t *testing.T, event core.Event) object {
	t.Helper()
	data, err := core.EncodeEvent(event)
	if err != nil {
		t.Fatal(err)
	}
	var o object
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func body(userID string, events ...object) string {
	data, _ := json.Marshal(object{"userId": userID, "events": events})
	return string(data)
}

// statuses posts events and returns the status of each.
func (s syncing) statuses(events ...object) string {
	s.t.Helper()
	return s.statusesOf(s.send("POST", "/api/events", body(s.userID.String(), events...), s.headers...))
}

func (s syncing) statusesOf(res response) string {
	s.t.Helper()
	s.is(res, 200)
	var answer struct{ Results []resultJSON }
	if err := json.Unmarshal([]byte(res.body), &answer); err != nil {
		s.t.Fatal(err, res.body)
	}
	var all []string
	for _, r := range answer.Results {
		all = append(all, r.Status)
		if (r.Status == "invalid") != (r.Error != "") {
			s.t.Errorf("result %+v: only an invalid event says why", r)
		}
	}
	return strings.Join(all, " ")
}

// eventsPage is what GET /api/events answers.
type eventsPage struct {
	UserID string
	Events []object
	More   bool
}

func (s syncing) get(query string) eventsPage {
	s.t.Helper()
	res := s.send("GET", "/api/events"+query, "", s.headers...)
	s.is(res, 200)
	var p eventsPage
	if err := json.Unmarshal([]byte(res.body), &p); err != nil || p.Events == nil {
		s.t.Fatal(err, res.body)
	}
	return p
}

// after is the query for the events that follow this one.
func after(event object) string {
	return fmt.Sprintf("?after=%.0f&receipt=%s", event["seq"], event["receipt"])
}

// pages returns the pages of a query, up to the last event.
func (s syncing) pages(query string) (all []eventsPage) {
	s.t.Helper()
	for {
		p := s.get(query)
		all = append(all, p)
		if !p.More {
			return all
		}
		if len(p.Events) == 0 {
			s.t.Fatal("an empty page says that there is more")
		}
		query = after(p.Events[len(p.Events)-1])
	}
}

// log returns all the events that the server has of the user.
func (s syncing) log() (all []object) {
	s.t.Helper()
	for _, p := range s.pages("") {
		all = append(all, p.Events...)
	}
	return all
}

// state is the log and the notes of the server, to compare before and after.
func (s syncing) state() string {
	s.t.Helper()
	log, _ := json.Marshal(s.log())
	var notes []any
	all, err := s.db.Notes(s.t.Context(), s.userID)
	if err != nil {
		s.t.Fatal(err)
	}
	gone, err := s.db.DeletedNotes(s.t.Context(), s.userID, time.Time{})
	if err != nil {
		s.t.Fatal(err)
	}
	for _, n := range append(all, gone...) {
		notes = append(notes, n)
	}
	data, _ := json.Marshal(notes)
	return string(log) + string(data)
}

// history is a note as another witt made it: created, edited, deleted and read.
type history struct {
	note                           core.Note
	created, edited, deleted, read core.Event
}

func newHistory(t *testing.T, userID uuid.UUID, shortID string) history {
	t.Helper()
	agent := core.Actor{Type: core.ActorAgent, ID: "claude-code"}
	note := core.EmptyNote(userID, shortID)
	var h history
	h.created = note.TextEvent(core.Revision{Number: 1, Content: "one #a", Reason: "first", Source: core.SourceCLI, Actor: agent, CreatedAt: eventAt})
	note = applied(t, note, h.created)
	h.edited = note.TextEvent(core.Revision{Number: 2, Content: "two #b", Source: core.SourceCLI, Actor: agent, CreatedAt: eventAt})
	note = applied(t, note, h.edited)
	h.deleted = note.TrashEvent(core.NoteDeleted, core.Actor{Type: core.ActorUser, ID: userID.String()}, core.SourceWeb, eventAt)
	note = applied(t, note, h.deleted)
	h.read = note.ReadEvent(note.TextEventID, agent, core.SourceCLI, eventAt)
	h.note = note
	return h
}

func applied(t *testing.T, note core.Note, event core.Event) core.Note {
	t.Helper()
	note, err := core.Apply(note, event)
	if err != nil {
		t.Fatal(err)
	}
	return note
}

func TestEventsAreAcceptedAndGivenAsTheyWereSent(t *testing.T) {
	s := newSyncing(t)
	empty := s.get("")
	equal(t, "userId", empty.UserID, s.userID.String())
	equal(t, "events", len(empty.Events), 0)
	equal(t, "more", empty.More, false)

	h := newHistory(t, s.userID, "abc234")
	all := []object{sent(t, h.created), sent(t, h.edited), sent(t, h.deleted), sent(t, h.read)}
	// The user of an event is that of the token, whatever it says.
	all[0]["userId"] = uuid.NewString()
	equal(t, "statuses", s.statuses(all...), "accepted accepted accepted accepted")
	delete(all[0], "userId")

	got := s.log()
	equal(t, "events", len(got), 4)
	for i, event := range got {
		equal(t, "seq", event["seq"], any(float64(i+1)))
		if event["receipt"] == "" || event["receipt"] == nil {
			t.Errorf("event %d has no receipt", i)
		}
		delete(event, "seq")
		delete(event, "receipt")
		want, _ := json.Marshal(all[i])
		have, _ := json.Marshal(event)
		equal(t, "event", string(have), string(want))
	}

	// The note is as the events give it: in the trash, and the read changed nothing.
	note, err := s.db.DeletedNote(t.Context(), s.userID, "abc234")
	if err != nil || note.Content != "two #b" || note.Revision != 2 || note.ID != h.note.ID || note.TrashEventID != h.deleted.ID {
		t.Errorf("note = %+v, %v", note, err)
	}

	// The same again is accepted and changes nothing, not even a receipt.
	before := s.state()
	equal(t, "again", s.statuses(all...), "accepted accepted accepted accepted")
	equal(t, "state", s.state(), before)

	// After an event, the page has those that follow it.
	next := s.get(after(s.log()[1]))
	equal(t, "events after 2", len(next.Events), 2)
	equal(t, "first of them", next.Events[0]["id"], any(h.deleted.ID.String()))
}

func TestAKnownEventWithOtherContentIsInvalid(t *testing.T) {
	s := newSyncing(t)
	h := newHistory(t, s.userID, "abc234")
	original := sent(t, h.created)
	equal(t, "first", s.statuses(original), "accepted")
	before := s.state()
	for name, change := range map[string]func(object){
		"content": func(o object) { o["payload"].(object)["content"] = "other" },
		"time":    func(o object) { o["createdAt"] = "2026-12-16T10:15:30.121Z" },
		"author":  func(o object) { o["actor"] = object{"type": "unknown"} },
		"source":  func(o object) { o["source"] = "web" },
	} {
		other := sent(t, h.created)
		change(other)
		equal(t, name, s.statuses(other), "invalid")
	}
	equal(t, "state", s.state(), before)
}

func TestEventsThatDoNotFollowAreStale(t *testing.T) {
	s := newSyncing(t)
	h, other := newHistory(t, s.userID, "abc234"), newHistory(t, s.userID, "xyz789")
	equal(t, "setup", s.statuses(sent(t, h.created), sent(t, h.edited), sent(t, h.deleted), sent(t, other.created)), "accepted accepted accepted accepted")
	before := s.state()

	// Made where the note had no second text and no deletion.
	first := applied(t, core.Note{}, h.created)
	agent := h.created.Actor
	ofOther := h.edited
	ofOther.ID, ofOther.ParentID = uuid.New(), other.created.ID
	missing := newHistory(t, s.userID, "mmmmmm")
	secondCreation := h.created
	secondCreation.ID = uuid.New()
	for name, event := range map[string]core.Event{
		"an edit of an older text":            first.TextEvent(core.Revision{Number: 2, Content: "late", Actor: agent, CreatedAt: eventAt}),
		"a second deletion, first of a chain": first.TrashEvent(core.NoteDeleted, agent, core.SourceWeb, eventAt),
		"a second creation":                   secondCreation,
		"a parent of another note":            ofOther,
		"an edit of a note that is not there": missing.edited,
		"a first deletion of such a note":     missing.deleted,
		"a read of such a note":               missing.read,
	} {
		equal(t, name, s.statuses(sent(t, event)), "stale")
	}
	equal(t, "state", s.state(), before)
}

func TestAReadOfANoteInTheTrashIsAccepted(t *testing.T) {
	s := newSyncing(t)
	h := newHistory(t, s.userID, "abc234")
	equal(t, "setup", s.statuses(sent(t, h.created), sent(t, h.edited), sent(t, h.deleted)), "accepted accepted accepted")
	before, err := s.db.DeletedNote(t.Context(), s.userID, "abc234")
	if err != nil {
		t.Fatal(err)
	}
	// Also a read of a text that the server does not have.
	gone := h.read
	gone.ID, gone.Payload.TextEventID = uuid.New(), uuid.New()
	equal(t, "reads", s.statuses(sent(t, h.read), sent(t, gone)), "accepted accepted")
	after, err := s.db.DeletedNote(t.Context(), s.userID, "abc234")
	if err != nil || fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("note = %+v, %v, want %+v", after, err, before)
	}
}

func TestATakenShortIDIsSaid(t *testing.T) {
	s := newSyncing(t)
	h, twin := newHistory(t, s.userID, "abc234"), newHistory(t, s.userID, "abc234")
	equal(t, "statuses", s.statuses(sent(t, h.created), sent(t, twin.created), sent(t, twin.edited), sent(t, twin.read)),
		"accepted taken stale stale")
	equal(t, "events", len(s.log()), 1)
}

func TestEventsOfAWrongFormAreInvalid(t *testing.T) {
	s := newSyncing(t)
	h := newHistory(t, s.userID, "abc234")
	equal(t, "setup", s.statuses(sent(t, h.created)), "accepted")
	before := s.state()

	edit := func(change func(object)) object {
		o := sent(t, h.edited)
		change(o)
		return o
	}
	payload := func(change func(object)) object {
		return edit(func(o object) { change(o["payload"].(object)) })
	}
	fresh := newHistory(t, s.userID, "nnnnnn")
	noID := sent(t, fresh.created)
	delete(noID, "id")
	noSubject := sent(t, fresh.created)
	noSubject["subjectId"] = uuid.Nil.String()
	// A trash event that follows the last one, which the note cannot take.
	restored := applied(t, core.Note{}, h.created).TrashEvent(core.NoteRestored, h.created.Actor, core.SourceWeb, eventAt)

	for name, event := range map[string]object{
		"unknown kind":             edit(func(o object) { o["kind"] = "note.tagged" }),
		"unknown source":           edit(func(o object) { o["source"] = "fax" }),
		"unknown author":           edit(func(o object) { o["actor"] = object{"type": "robot"} }),
		"not a note":               edit(func(o object) { o["subjectType"] = "tags" }),
		"wrong revision number":    payload(func(p object) { p["revision"] = 3 }),
		"blank text":               payload(func(p object) { p["content"] = " \n\t " }),
		"no parent":                edit(func(o object) { delete(o, "parentId") }),
		"no id":                    noID,
		"no subject":               noSubject,
		"a restore of a live note": sent(t, restored),
		"an unknown field":         edit(func(o object) { o["mood"] = "fine" }),
		"an unknown payload field": payload(func(p object) { p["mood"] = "fine" }),
		"an unknown author field":  edit(func(o object) { o["actor"].(object)["mood"] = "fine" }),
		"a field of another type":  edit(func(o object) { o["source"] = 1 }),
		"an id that is none":       edit(func(o object) { o["parentId"] = "one" }),
		"a time with a zone":       edit(func(o object) { o["createdAt"] = "2026-12-16T10:15:30.120+01:00" }),
		"a time with more digits":  edit(func(o object) { o["createdAt"] = "2026-12-16T10:15:30.1204Z" }),
		"a time without a part":    edit(func(o object) { o["createdAt"] = "2026-12-16T10:15:30Z" }),
		"no time":                  edit(func(o object) { delete(o, "createdAt") }),
	} {
		equal(t, name, s.statuses(event), "invalid")
	}

	// Broken bytes cannot be made with an encoder.
	broken := strings.Replace(body(s.userID.String(), sent(t, h.edited)), "two #b", "two \xff", 1)
	equal(t, "not UTF-8", s.statusesOf(s.send("POST", "/api/events", broken, s.headers...)), "invalid")
	equal(t, "state", s.state(), before)

	// One that is refused does not stop the rest, and each result has its id.
	bad := edit(func(o object) { o["kind"] = "note.tagged" })
	res := s.send("POST", "/api/events", body(s.userID.String(), bad, sent(t, h.edited)), s.headers...)
	equal(t, "statuses", s.statusesOf(res), "invalid accepted")
	if !strings.Contains(res.body, h.edited.ID.String()) {
		t.Errorf("no id in %s", res.body)
	}
}

func TestEventsOfAnotherAccountAreNotTaken(t *testing.T) {
	s := newSyncing(t)
	h := newHistory(t, s.userID, "abc234")
	for _, userID := range []string{uuid.NewString(), "", "local"} {
		c := s.client
		c.refused(c.send("POST", "/api/events", body(userID, sent(t, h.created)), s.headers...), 403)
	}
	equal(t, "events", len(s.log()), 0)
}

func TestPostCutOffHalfway(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	c := newClientAt(t, built, Hosted, path)
	s := syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
	h := newHistory(t, s.userID, "abc234")
	events := []object{sent(t, h.created), sent(t, h.edited), sent(t, h.deleted)}

	whole := body(s.userID.String(), events...)
	c.refused(c.send("POST", "/api/events", whole[:len(whole)/2], s.headers...), 400)
	equal(t, "events of a cut body", len(s.log()), 0)
	c.refused(c.send("POST", "/api/events", whole, append(s.headers, "Content-Type", "text/plain")...), 415)
	equal(t, "events of a body that is not JSON", len(s.log()), 0)

	// The server fails at the second event: the first is kept.
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TRIGGER cut BEFORE INSERT ON events WHEN NEW.id = '` + h.edited.ID.String() + `' BEGIN SELECT RAISE(ABORT, 'cut'); END`); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("POST", "/api/events", whole, s.headers...), 500)
	equal(t, "events after the failure", len(s.log()), 1)
	if _, err := conn.Exec(`DROP TRIGGER cut`); err != nil {
		t.Fatal(err)
	}
	equal(t, "again", s.statuses(events...), "accepted accepted accepted")
	equal(t, "events", len(s.log()), 3)
}

func TestAWrongAfter(t *testing.T) {
	s := newSyncing(t)
	h := newHistory(t, s.userID, "abc234")
	equal(t, "setup", s.statuses(sent(t, h.created), sent(t, h.edited)), "accepted accepted")
	log := s.log()
	first := log[0]["receipt"].(string)

	for _, after := range []string{"x", "-1", "1.5"} {
		s.client.refused(s.send("GET", "/api/events?after="+after, "", s.headers...), 400)
	}
	for _, query := range []string{"?after=1", "?after=1&receipt=other", "?after=2&receipt=" + first, "?after=3&receipt=" + first} {
		s.client.refused(s.send("GET", "/api/events"+query, "", s.headers...), 409)
	}
	// From the start, a receipt means nothing.
	equal(t, "after 0", len(s.get("?after=0&receipt=other").Events), 2)
	equal(t, "after the last", len(s.get("?after=2&receipt="+log[1]["receipt"].(string)).Events), 0)
}

func TestPagesOfEvents(t *testing.T) {
	s := newSyncing(t)
	// notes returns creations of new notes with a text of a size.
	made := 0
	notes := func(count, size int) (events []object) {
		for range count {
			made++
			note := core.EmptyNote(s.userID, "n"+fmt.Sprintf("%05s", strconv.Itoa(made)))
			events = append(events, sent(t, note.TextEvent(core.Revision{
				Number: 1, Content: strings.Repeat("x", size), Actor: core.Actor{Type: core.ActorUnknown}, CreatedAt: eventAt,
			})))
		}
		return events
	}
	query := "" // for the events of the next case alone
	for _, c := range []struct {
		events []object
		pages  string
	}{
		{notes(100, 10), "[100]"},
		{notes(201, 10), "[100 100 1]"},
		{notes(5, 50_000), "[2 2 1]"},
		// One event is given, however large it is.
		{append(notes(1, 2<<20), notes(1, 10)...), "[1 1]"},
	} {
		s.statuses(c.events...)
		var sizes []int
		for _, p := range s.pages(query) {
			sizes = append(sizes, len(p.Events))
			query = after(p.Events[len(p.Events)-1])
		}
		equal(t, "pages", fmt.Sprint(sizes), c.pages)
	}
}

func TestEventsOfTwoUsers(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
	c.signUp("bob")
	user, err := c.db.User(t.Context(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := syncOf(c, user.ID, "0123456789abcdef0123456789abcdef-bobs")

	hers := newHistory(t, alice.userID, "abc234")
	equal(t, "alice", alice.statuses(sent(t, hers.created), sent(t, hers.edited)), "accepted accepted")
	// Bob's note may have the same short id, and Bob's order is Bob's own.
	his := newHistory(t, bob.userID, "abc234")
	equal(t, "bob", bob.statuses(sent(t, his.created)), "accepted")
	equal(t, "bob's events", len(bob.log()), 1)
	equal(t, "bob's first number", bob.log()[0]["seq"], any(1.0))
	equal(t, "alice's events", len(alice.log()), 2)
	equal(t, "userId", bob.get("").UserID, bob.userID.String())

	// A number and receipt of Alice's is none of Bob's.
	c.refused(c.send("GET", "/api/events?after=1&receipt="+alice.log()[0]["receipt"].(string), "", bob.headers...), 409)

	// Nothing of Alice's is within Bob's reach.
	before := alice.state()
	equal(t, "her event", bob.statuses(sent(t, hers.created)), "invalid")
	equal(t, "an edit of her note", bob.statuses(sent(t, hers.deleted)), "stale")
	equal(t, "a read of her note", bob.statuses(sent(t, hers.read)), "stale")
	taken := hers.created
	taken.ID = uuid.New()
	taken.Payload.ShortID = "zzzzzz"
	equal(t, "a note with the id of hers", bob.statuses(sent(t, taken)), "invalid")
	c.refused(c.send("POST", "/api/events", body(alice.userID.String()), bob.headers...), 403)
	equal(t, "alice's state", alice.state(), before)
	equal(t, "bob's events after", len(bob.log()), 1)
}

func TestEachTokenOpensOnlyItsOwn(t *testing.T) {
	c := accountsClient(t, Hosted)
	api := c.token()
	s := syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
	session := c.signUp("alice")
	h := newHistory(t, s.userID, "abc234")
	give := body(s.userID.String(), sent(t, h.created))

	for name, headers := range map[string][]string{
		"the API token": api,
		"a session":     session,
		"nothing":       nil,
		"another token": {"Authorization", "Bearer " + testSyncToken + "x"},
		// A request with the header is judged by it alone.
		"a session and the API token": append(append([]string{}, session...), api...),
	} {
		for _, method := range []string{"GET", "POST"} {
			res := c.send(method, "/api/events", give, headers...)
			c.refused(res, 401)
			equal(t, name+" challenge", res.header.Get("WWW-Authenticate"), `Bearer realm="witt"`)
		}
	}
	equal(t, "events", len(s.log()), 0)

	for _, path := range []string{"/api/notes", "/api/user"} {
		c.refused(c.send("GET", path, "", s.headers...), 401)
	}
	c.refused(c.send("GET", "/api/events/"+uuid.NewString(), "", api...), 401)
	c.refused(c.send("GET", "/api/events/"+uuid.NewString(), "", s.headers...), 404)
	c.refused(c.send("POST", "/api/notes", `{"content":"x"}`, s.headers...), 401)
	c.is(c.send("GET", "/notes/abc234", "", s.headers...), 303)
	equal(t, "notes", len(c.list(c.send("GET", "/api/notes", "", api...), 200)), 0)
	c.refused(c.send("PUT", "/api/events", give, s.headers...), 405)
}

func TestOnlyTheHostedServerExchangesEvents(t *testing.T) {
	for name, mode := range map[string]Mode{"local": Local, "desktop": Desktop} {
		c := accountsClient(t, mode)
		s := syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
		var session []string
		if mode == Local {
			c.refused(c.send("GET", "/api/events", "", s.headers...), 401)
			session = c.signUp("alice")
		}
		c.refused(c.send("GET", "/api/events", "", session...), 404)
		c.refused(c.send("POST", "/api/events", body(s.userID.String()), session...), 404)
		// Nor are its events put in order.
		c.is(c.send("POST", "/api/notes", `{"content":"x"}`, session...), 201)
		events, err := c.db.EventsAfter(t.Context(), userOf(c.t, c.app).ID, 0, 10)
		if err != nil || len(events) != 0 {
			t.Errorf("%s: numbered events = %v, %v, want none", name, events, err)
		}
	}
}

// What is made on the hosted page has its place at once.
func TestTheHostedServerPutsItsOwnEventsInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	before := newClientAt(t, built, Desktop, path)
	before.create("from before")

	c := newClientAt(t, built, Hosted, path)
	s := syncOf(c, userOf(c.t, c.app).ID, testSyncToken)
	equal(t, "events at start", len(s.log()), 1)
	c.is(c.send("POST", "/api/notes", `{"content":"made now"}`, c.token()...), 201)
	log := s.log()
	equal(t, "events", len(log), 2)
	equal(t, "number", log[1]["seq"], any(2.0))
}
