package server

import (
	"reflect"
	"strings"
	"testing"
)

// authors returns the authors of the revisions of a note, the oldest first.
func (c *client) authors(id string, headers ...string) []any {
	c.t.Helper()
	var all []any
	for _, revision := range c.list(c.send("GET", "/api/notes/"+id+"/history", "", headers...), 200) {
		all = append(all, revision["actor"])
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
	want := []any{map[string]any{"type": "user", "id": aliceUser.ID.String()}}
	if got := c.authors(mine, alice...); !reflect.DeepEqual(got, want) {
		t.Errorf("authors of a session = %v, want %v", got, want)
	}
	byProgram := c.is(c.send("POST", "/api/notes", `{"content":"by a program"}`, token...), 201)["id"].(string)
	want = []any{map[string]any{"type": "agent"}}
	if got := c.authors(byProgram, token...); !reflect.DeepEqual(got, want) {
		t.Errorf("authors of the token = %v, want %v", got, want)
	}
}

func TestAppendedRevisionsKeepOrGetAnAuthor(t *testing.T) {
	c := newClient(t, built)
	person := map[string]any{"type": "user", "id": c.app.User().ID.String()}
	body := `{"after":0,"revisions":[
		{"number":1,"content":"a","source":"cli","actor":{"type":"agent","id":"claude-code"},"createdAt":"2026-12-16T10:15:30.000Z"},
		{"number":2,"content":"b","source":"web","createdAt":"2026-12-16T10:15:30.000Z"},
		{"number":3,"content":"c","source":"api","createdAt":"2026-12-16T10:15:30.000Z"},
		{"number":4,"content":"d","source":"cli","createdAt":"2026-12-16T10:15:30.000Z"},
		{"number":5,"content":"e","source":"","createdAt":"2026-12-16T10:15:30.000Z"}]}`
	c.is(c.send("POST", "/api/notes/abc234/revisions", body), 201)
	want := []any{
		map[string]any{"type": "agent", "id": "claude-code"}, person, map[string]any{"type": "agent"},
		map[string]any{"type": "unknown"}, map[string]any{"type": "unknown"},
	}
	if got := c.authors("abc234"); !reflect.DeepEqual(got, want) {
		t.Errorf("authors = %v, want %v", got, want)
	}

	for _, actor := range []string{`{"type":"robot"}`, `{"type":"user"}`, `{"type":"agent","id":"Not A Name"}`, `{"id":"x"}`, `"me"`} {
		body := strings.Replace(revisionsBody(5, "f"), `"number"`, `"actor":`+actor+`,"number"`, 1)
		c.refused(c.send("POST", "/api/notes/abc234/revisions", body), 400)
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
		{"POST", "/api/notes/abc234/revisions", strings.Replace(revisionsBody(0, "CONTENT"), "CONTENT", "a\xffb", 1)},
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
