package server

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// authors returns the authors of the revisions of a note of the user, the
// oldest first.
func (c *client) authors(userID uuid.UUID, id string) []core.Actor {
	c.t.Helper()
	note, err := c.db.Note(c.t.Context(), userID, id)
	if err != nil {
		c.t.Fatal(err)
	}
	revisions, err := c.db.Revisions(c.t.Context(), userID, note.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	var all []core.Actor
	for _, revision := range slices.Backward(revisions) {
		all = append(all, revision.Actor)
	}
	return all
}

func TestChangesBySessionAndTokenHaveTheirAuthor(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token() // of the installation's user
	alice := c.signUp("alice")
	aliceUser, err := c.db.User(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}

	mine := c.is(c.send("POST", "/api/notes", `{"content":"by hand"}`, alice...), 201)["id"].(string)
	want := []core.Actor{{Type: core.ActorUser, ID: aliceUser.ID.String()}}
	if got := c.authors(aliceUser.ID, mine); !reflect.DeepEqual(got, want) {
		t.Errorf("authors of a session = %v, want %v", got, want)
	}
	byProgram := c.is(c.send("POST", "/api/notes", `{"content":"by a program"}`, token...), 201)["id"].(string)
	want = []core.Actor{{Type: core.ActorAgent}}
	if got := c.authors(userOf(c.t, c.app).ID, byProgram); !reflect.DeepEqual(got, want) {
		t.Errorf("authors of the token = %v, want %v", got, want)
	}
}

func TestBodyThatIsNotUTF8IsRefused(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	for _, r := range []struct{ method, target, body string }{
		{"POST", "/api/notes", "{\"content\":\"a\xffb\"}"},
		{"POST", "/api/notes", "{\"content\":\"text\",\"reason\":\"a\xffb\"}"},
		{"PUT", "/api/notes/" + id, "{\"content\":\"a\xffb\",\"revision\":1}"},
		{"PATCH", "/api/notes/" + id, "{\"revision\":1,\"edits\":[{\"op\":\"append\",\"text\":\"a\xffb\"}]}"},
	} {
		message := c.send(r.method, r.target, r.body)
		c.refused(message, 400)
		if !strings.Contains(message.body, "not UTF-8") {
			t.Errorf("%s %s: %s, want that the text is not UTF-8", r.method, r.target, message.body)
		}
	}
	equal(t, "notes", len(c.list(c.send("GET", "/api/notes", ""), 200)), 1)
	equal(t, "revision", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["revision"], any(1.0))
}
