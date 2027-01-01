package server

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// reads returns who read which revision of the user's note, through what, the
// oldest read first.
func (c *client) reads(userID uuid.UUID, id string) []string {
	c.t.Helper()
	note, err := c.db.Note(c.t.Context(), userID, id)
	if err != nil {
		c.t.Fatal(err)
	}
	events, err := c.db.NoteEvents(c.t.Context(), userID, note.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	revisions := map[uuid.UUID]int{}
	all := []string{}
	for _, e := range events {
		if e.Kind != core.NoteRead {
			revisions[e.ID] = e.Payload.Revision
			continue
		}
		all = append(all, fmt.Sprintf("%s %s %s %d", e.Source, e.Actor.Type, e.Actor.ID, revisions[e.Payload.TextEventID]))
	}
	return all
}

// counts returns what GET of the reads answers, without the times.
func (c *client) counts(id string, headers ...string) []string {
	c.t.Helper()
	all := []string{}
	for _, read := range c.list(c.send("GET", "/api/notes/"+id+"/reads", "", headers...), 200) {
		actor := read["actor"].(map[string]any)
		name, _ := actor["id"].(string)
		if read["lastAt"] == "" {
			c.t.Errorf("read by %v %v has no time", actor["type"], name)
		}
		all = append(all, fmt.Sprintf("%v %s %v", actor["type"], name, read["count"]))
	}
	return all
}

func (c *client) userID(username string) uuid.UUID {
	c.t.Helper()
	user, err := c.db.User(c.t.Context(), username)
	if err != nil {
		c.t.Fatal(err)
	}
	return user.ID
}

func sameReads(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	equal(t, what, fmt.Sprintf("%q", got), fmt.Sprintf("%q", want))
}

func TestTheTokenReadsAreRecordedAndThePageOnesAreSaid(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token() // of the installation's user
	installation := userOf(t, c.app).ID
	id := c.is(c.send("POST", "/api/notes", `{"content":"one"}`, token...), 201)["id"].(string)
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1}`, token...), 200)

	c.is(c.send("GET", "/api/notes/"+id, "", token...), 200)
	c.is(c.send("GET", "/api/notes/"+id+"/revisions/1", "", token...), 200)
	c.list(c.send("GET", "/api/notes", "", token...), 200)
	c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", token...), 200)
	sameReads(t, "reads of the token", c.reads(installation, id), "api agent  2", "api agent  1")

	// The token cannot count as the person, nor see who reads.
	c.refused(c.send("POST", "/api/notes/"+id+"/reads", `{"revision":2}`, token...), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/reads", "", token...), 404)
	equal(t, "reads", len(c.reads(installation, id)), 2)

	// What is not there is not read.
	c.refused(c.send("GET", "/api/notes/abc234", "", token...), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/revisions/3", "", token...), 404)
	equal(t, "reads", len(c.reads(installation, id)), 2)
}

func TestThePersonSaysWhatWasRead(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	aliceID, bobID := c.userID("alice"), c.userID("bob")
	id := c.is(c.send("POST", "/api/notes", `{"content":"one"}`, alice...), 201)["id"].(string)
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1}`, alice...), 200)
	his := c.is(c.send("POST", "/api/notes", `{"content":"his"}`, bob...), 201)["id"].(string)

	// Loading the page records nothing.
	c.is(c.send("GET", "/api/notes/"+id, "", alice...), 200)
	c.is(c.send("GET", "/api/notes/"+id+"/revisions/1", "", alice...), 200)
	c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", alice...), 200)
	sameReads(t, "no reads", c.counts(id, alice...))

	res := c.send("POST", "/api/notes/"+id+"/reads", `{"revision":1}`, alice...)
	equal(t, "status", res.status, 204)
	equal(t, "body", res.body, "")
	c.send("POST", "/api/notes/"+id+"/reads", `{"revision":2}`, alice...)
	c.send("POST", "/api/notes/"+his+"/reads", `{"revision":1}`, bob...)
	sameReads(t, "reads of alice", c.reads(aliceID, id), "web user "+aliceID.String()+" 1", "web user "+aliceID.String()+" 2")
	sameReads(t, "reads of bob", c.reads(bobID, his), "web user "+bobID.String()+" 1")
	sameReads(t, "counts", c.counts(id, alice...), "user  2")

	// Neither an unknown note nor another's, nor an unknown revision.
	c.refused(c.send("POST", "/api/notes/abc234/reads", `{"revision":1}`, alice...), 404)
	c.refused(c.send("GET", "/api/notes/abc234/reads", "", alice...), 404)
	c.refused(c.send("POST", "/api/notes/"+id+"/reads", `{"revision":1}`, bob...), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/reads", "", bob...), 404)
	c.refused(c.send("POST", "/api/notes/"+id+"/reads", `{"revision":3}`, alice...), 404)
	c.refused(c.send("POST", "/api/notes/"+id+"/reads", `{}`, alice...), 404)
	c.refused(c.send("POST", "/api/notes/"+id+"/reads", `{"revision":1}`), 401)
	equal(t, "reads", len(c.reads(aliceID, id)), 2)
}

func TestThePersonOfALocalServerAndOfTheDesktop(t *testing.T) {
	local := accountsClient(t, Local)
	// A sign-up on this computer claims the user of the installation.
	session := local.signUp("alice", "RemoteAddr", "127.0.0.1:1000")
	for name, c := range map[string]*client{"local": local, "desktop": newClient(t, built)} {
		var headers []string
		if name == "local" {
			headers = session
		}
		user := userOf(t, c.app).ID
		id := c.is(c.send("POST", "/api/notes", `{"content":"one"}`, headers...), 201)["id"].(string)
		c.is(c.send("GET", "/api/notes/"+id, "", headers...), 200)
		equal(t, name+" reads by loading", len(c.reads(user, id)), 0)
		equal(t, name+" status", c.send("POST", "/api/notes/"+id+"/reads", `{"revision":1}`, headers...).status, 204)
		sameReads(t, name+" reads", c.reads(user, id), "web user "+user.String()+" 1")
	}
}

func TestReadsAreCountedByAuthor(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	record := func(actor core.Actor, times int) {
		t.Helper()
		for range times {
			if err := c.app.WithActor(actor).RecordRead(t.Context(), id, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	record(core.Actor{Type: core.ActorAgent, ID: "codex"}, 2)
	record(core.Actor{Type: core.ActorUnknown}, 1)
	record(core.Actor{Type: core.ActorAgent}, 3)
	record(core.Actor{Type: core.ActorAgent, ID: "claude-code"}, 4)
	// The person comes first, and then the others, by their names if witt knows them.
	record(core.Actor{Type: core.ActorUser, ID: userOf(t, c.app).ID.String()}, 1)
	record(c.another("anna"), 2)
	record(core.Actor{Type: core.ActorUser, ID: uuid.NewString()}, 3)
	sameReads(t, "counts", c.counts(id), "user  1", "user another person 3", "user anna 2",
		"agent claude-code 4", "agent  3", "agent codex 2", "unknown  1")
}

// another makes another user, and returns them as an author.
func (c *client) another(username string) core.Actor {
	c.t.Helper()
	user := core.NewUser(username, time.Now())
	if err := c.db.CreateUser(c.t.Context(), user); err != nil {
		c.t.Fatal(err)
	}
	return core.Actor{Type: core.ActorUser, ID: user.ID.String()}
}

func TestWhatAnotherPersonWritesIsUnreadAndHasTheirName(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	anna := c.app.WithActor(c.another("anna"))
	c.send("POST", "/api/notes/"+id+"/reads", `{"revision":1}`)
	unread := func() bool {
		t.Helper()
		return c.list(c.send("GET", "/api/notes", ""), 200)[0]["unread"] == true
	}
	equal(t, "unread", unread(), false)

	time.Sleep(2 * time.Millisecond) // the times have milliseconds
	if _, err := anna.Write(t.Context(), id, app.Base{}, "two", ""); err != nil {
		t.Fatal(err)
	}
	equal(t, "unread after a change", unread(), true)
	// What she has read, the person has not.
	if err := anna.RecordRead(t.Context(), id, 2); err != nil {
		t.Fatal(err)
	}
	equal(t, "unread after a read of hers", unread(), true)
	c.send("POST", "/api/notes/"+id+"/reads", `{"revision":2}`)
	equal(t, "unread after a read", unread(), false)

	revisions := c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)
	hers, own := revisions[0]["actor"].(map[string]any), revisions[1]["actor"].(map[string]any)
	equal(t, "her name", hers["id"], any("anna"))
	equal(t, "own name", own["id"], nil)
	hers = c.is(c.send("GET", "/api/notes/"+id+"/revisions/2", ""), 200)["actor"].(map[string]any)
	equal(t, "her name in the revision", hers["id"], any("anna"))
}

func TestUnreadNotes(t *testing.T) {
	c := accountsClient(t, Local)
	session := c.signUp("alice", "RemoteAddr", "127.0.0.1:1000")
	token := c.token()
	create := func(content string, headers []string) string {
		t.Helper()
		return c.is(c.send("POST", "/api/notes", `{"content":"`+content+`"}`, headers...), 201)["id"].(string)
	}
	change := func(id string, revision int, headers []string) {
		t.Helper()
		c.is(c.send("PUT", "/api/notes/"+id, fmt.Sprintf(`{"content":"changed %d","revision":%d}`, revision, revision), headers...), 200)
	}
	read := func(id string, revision int) {
		t.Helper()
		equal(t, "status", c.send("POST", "/api/notes/"+id+"/reads", fmt.Sprintf(`{"revision":%d}`, revision), session...).status, 204)
	}
	unread := func(what string, want ...string) {
		t.Helper()
		got := []string{}
		for _, note := range c.list(c.send("GET", "/api/notes", "", session...), 200) {
			if note["unread"] == true {
				got = append(got, note["id"].(string))
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		sameReads(t, what, got, want...)
	}

	before := create("before", token)
	own := create("own", session)
	unread("before the first read")
	read(own, 1)
	unread("a text from before the first read")

	time.Sleep(2 * time.Millisecond) // the times have milliseconds
	made := create("made", token)
	change(own, 1, token)
	unread("made and changed by a program", made, own)
	for _, note := range c.list(c.send("GET", "/api/notes", "", token...), 200) {
		if _, told := note["unread"]; told {
			t.Error("the token is told what is unread")
		}
	}

	// What a program reads, and an older text, do not count.
	c.is(c.send("GET", "/api/notes/"+made, "", token...), 200)
	read(own, 1)
	unread("still not read", made, own)
	read(made, 1)
	read(own, 2)
	unread("read")

	change(before, 1, token)
	unread("changed since", before)
	change(before, 2, session)
	unread("changed by the person")
}
