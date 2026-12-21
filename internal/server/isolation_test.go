package server

import (
	"strings"
	"testing"
)

// These tests check that two signed-in users never see each other's notes,
// through every method of the API.

func TestUsersSeeOnlyTheirNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	secret := c.is(c.send("POST", "/api/notes", `{"content":"secret needle #private"}`, alice...), 201)["id"].(string)
	c.is(c.send("PUT", "/api/notes/"+secret, `{"content":"secret needle two #private","revision":1}`, alice...), 200)
	deleted := c.is(c.send("POST", "/api/notes", `{"content":"deleted needle"}`, alice...), 201)["id"].(string)
	c.is(c.send("DELETE", "/api/notes/"+deleted, "", alice...), 204)
	mine := c.is(c.send("POST", "/api/notes", `{"content":"bob's own"}`, bob...), 201)["id"].(string)

	// Lists and searches.
	for _, target := range []string{"/api/notes", "/api/notes?q=needle", "/api/notes?tags=private", "/api/notes?deleted=include", "/api/notes?deleted=include&q=needle"} {
		for _, n := range c.list(c.send("GET", target, "", bob...), 200) {
			equal(t, target+": bob's list holds only bob's note", n["id"], any(mine))
		}
	}
	equal(t, "search for alice's text", len(c.list(c.send("GET", "/api/notes?q=needle", "", bob...), 200)), 0)
	equal(t, "alice's list", len(c.list(c.send("GET", "/api/notes", "", alice...), 200)), 1)

	// Everything about a note by its id.
	for _, id := range []string{secret, deleted} {
		for _, path := range []string{"", "/revisions", "/history", "/revisions/1"} {
			res := c.send("GET", "/api/notes/"+id+path, "", bob...)
			c.refused(res, 404)
			if strings.Contains(res.body, "needle") {
				t.Errorf("%s leaks: %s", path, res.body)
			}
		}
		c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"taken","revision":1}`, bob...), 404)
		c.refused(c.send("PATCH", "/api/notes/"+id, `{"edits":[{"op":"append","text":"taken"}],"revision":1}`, bob...), 404)
		c.refused(c.send("DELETE", "/api/notes/"+id, "", bob...), 404)
		c.refused(c.send("POST", "/api/trash/"+id+"/restore", "", bob...), 404)
	}
	equal(t, "bob's trash", len(c.list(c.send("GET", "/api/trash", "", bob...), 200)), 0)
	equal(t, "alice's trash", len(c.list(c.send("GET", "/api/trash", "", alice...), 200)), 1)

	// What bob tried changed nothing of alice's.
	read := c.is(c.send("GET", "/api/notes/"+secret, "", alice...), 200)
	equal(t, "alice's content", read["content"], any("secret needle two #private"))
	equal(t, "alice's revision", read["revision"], any(2.0))
	c.is(c.send("POST", "/api/trash/"+deleted+"/restore", "", alice...), 200)
}

func TestAppendWithTheSameIDForTwoUsers(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	c.is(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(0, "alice's one"), alice...), 201)
	c.is(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(0, "bob's one", "bob's two"), bob...), 201)

	equal(t, "alice's note", c.is(c.send("GET", "/api/notes/abc234", "", alice...), 200)["content"], any("alice's one"))
	bobs := c.is(c.send("GET", "/api/notes/abc234", "", bob...), 200)
	equal(t, "bob's note", bobs["content"], any("bob's two"))
	equal(t, "alice's history", len(c.list(c.send("GET", "/api/notes/abc234/history", "", alice...), 200)), 1)
	equal(t, "bob's history", len(c.list(c.send("GET", "/api/notes/abc234/history", "", bob...), 200)), 2)

	// Appending after a revision that only the other user's note has is a clash
	// in one's own note, not a write to the other's.
	c.refused(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(2, "alice's three"), alice...), 409)
	equal(t, "alice's note after", c.is(c.send("GET", "/api/notes/abc234", "", alice...), 200)["content"], any("alice's one"))
	c.is(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(1, "alice's two"), alice...), 200)
	equal(t, "bob's note after", c.is(c.send("GET", "/api/notes/abc234", "", bob...), 200)["content"], any("bob's two"))
}

func TestTokenSeesOnlyItsUsersNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token()
	alice := c.signUp("alice")
	c.is(c.send("POST", "/api/notes", `{"content":"alice's"}`, alice...), 201)
	mine := c.is(c.send("POST", "/api/notes", `{"content":"token's"}`, token...), 201)["id"].(string)
	notes := c.list(c.send("GET", "/api/notes?deleted=include", "", token...), 200)
	equal(t, "token's notes", len(notes), 1)
	equal(t, "token's note", notes[0]["id"], any(mine))
}
