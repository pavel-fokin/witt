package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

// These tests send requests to the handler, which works on a real app and
// database, and check the answers against the API as the web page uses it.

var built = fstest.MapFS{
	"index.html":           {Data: []byte("<html>page</html>")},
	"assets/app.js":        {Data: []byte("console.log(1)")},
	"apple-touch-icon.png": {Data: []byte("\x89PNG\r\n\x1a\n")},
	"manifest.webmanifest": {Data: []byte(`{"name":"witt"}`)},
}

type response struct {
	status int
	header http.Header
	body   string
}

type client struct {
	t       *testing.T
	app     *app.App
	db      *db.DB
	handler http.Handler
	host    string // the Host of a request without one
}

// newClient serves the notes as the desktop app does, without sign-in.
func newClient(t *testing.T, frontend fstest.MapFS) *client {
	t.Helper()
	return newClientAt(t, frontend, Desktop, filepath.Join(t.TempDir(), "test.db"))
}

func newClientAt(t *testing.T, frontend fstest.MapFS, mode Mode, path string) *client {
	t.Helper()
	d, err := db.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	a, err := app.New(t.Context(), d, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	host := "localhost:8080"
	if mode == Hosted {
		host = loginHost
	}
	handler, err := New(a, frontend, Config{Mode: mode, Host: loginHost, Store: d})
	if err != nil {
		t.Fatal(err)
	}
	return &client{t, a, d, handler, host}
}

// send makes a request to the server's host. A body is sent as JSON. headers
// are pairs of a name and a value; the pseudo-header RemoteAddr sets the
// address that the request comes from.
func (c *client) send(method, target, body string, headers ...string) response {
	c.t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = c.host
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(headers); i += 2 {
		switch headers[i] {
		case "Host":
			r.Host = headers[i+1]
		case "RemoteAddr":
			r.RemoteAddr = headers[i+1]
		default:
			r.Header.Set(headers[i], headers[i+1])
		}
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, r)
	result := w.Result()
	text, _ := io.ReadAll(result.Body)
	return response{result.StatusCode, result.Header, string(text)}
}

// is checks the status and returns the body decoded.
func (c *client) is(res response, status int) map[string]any {
	c.t.Helper()
	if res.status != status {
		c.t.Fatalf("status = %d, want %d: %s", res.status, status, res.body)
	}
	var decoded map[string]any
	if strings.HasPrefix(res.body, "{") {
		if err := json.Unmarshal([]byte(res.body), &decoded); err != nil {
			c.t.Fatal(err, res.body)
		}
	}
	return decoded
}

// list checks the status and returns the body, which is an array, decoded.
func (c *client) list(res response, status int) []map[string]any {
	c.t.Helper()
	if res.status != status {
		c.t.Fatalf("status = %d, want %d: %s", res.status, status, res.body)
	}
	var decoded []map[string]any
	if err := json.Unmarshal([]byte(res.body), &decoded); err != nil || decoded == nil {
		c.t.Fatalf("not an array: %v: %s", err, res.body)
	}
	return decoded
}

// refused checks that a request is answered with an error of the status and
// that the message is in the body.
func (c *client) refused(res response, status int) string {
	c.t.Helper()
	body := c.is(res, status)
	message, _ := body["error"].(string)
	if message == "" || len(body) != 1 {
		c.t.Fatalf("body = %s, want only an error", res.body)
	}
	return message
}

// create makes a note and returns its id.
func (c *client) create(content string) string {
	c.t.Helper()
	body, _ := json.Marshal(map[string]any{"content": content, "reason": "r"})
	return c.is(c.send("POST", "/api/notes", string(body)), 201)["id"].(string)
}

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestUser(t *testing.T) {
	c := newClient(t, built)
	res := c.send("GET", "/api/user", "")
	equal(t, "username", c.is(res, 200)["username"], any("local"))
	equal(t, "content type", res.header.Get("Content-Type"), "application/json")
}

func TestCreateAndRead(t *testing.T) {
	c := newClient(t, built)
	created := c.is(c.send("POST", "/api/notes", `{"content":"# Title\n\nText.\n\n#B #a\n","reason":" why "}`), 201)
	id := created["id"].(string)
	equal(t, "title", created["title"], any("Title"))
	equal(t, "content", created["content"], any("# Title\n\nText.\n\n#B #a"))
	equal(t, "revision", created["revision"], any(1.0))
	equal(t, "tags", strings.Join(toStrings(created["tags"]), ","), "b,a")
	if updated, _ := created["updatedAt"].(string); !strings.HasSuffix(updated, "Z") || len(updated) != len("2026-12-16T10:15:30.000Z") {
		t.Errorf("updatedAt = %q", updated)
	}

	read := c.is(c.send("GET", "/api/notes/"+id, ""), 200)
	equal(t, "read content", read["content"], created["content"])
	equal(t, "read id", read["id"], any(id))

	revisions := c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)
	equal(t, "revisions", len(revisions), 1)
	equal(t, "reason", revisions[0]["reason"], any("why"))
	equal(t, "source", revisions[0]["source"], any("web"))
}

func TestNoteWithoutTagsHasEmptyList(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	for _, res := range []response{c.send("GET", "/api/notes/"+id, ""), c.send("GET", "/api/notes/"+id+"/revisions/1", ""), c.send("GET", "/api/notes", "")} {
		if !strings.Contains(res.body, `"tags":[]`) {
			t.Errorf("no empty tags in %s", res.body)
		}
	}
}

const tagsMessage = "Leave out tags: they are read from the content, where they are written as #tag."

func TestCreateRefuses(t *testing.T) {
	c := newClient(t, built)
	for _, body := range []string{
		`{"content":"  \n"}`,
		`{"content":"x","tags":[]}`,
		`{"content":"x","tags":null}`,
		`{not json`,
		``,
	} {
		c.refused(c.send("POST", "/api/notes", body, "Content-Type", "application/json"), 400)
	}
	equal(t, "message", c.refused(c.send("POST", "/api/notes", `{"content":""}`), 400), "no content")
	equal(t, "tags message", c.refused(c.send("POST", "/api/notes", `{"content":"x","tags":["a"]}`), 400), tagsMessage)
	equal(t, "notes", len(c.list(c.send("GET", "/api/notes", ""), 200)), 0)
}

func TestBodyMustBeJSON(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	for _, contentType := range []string{"text/plain", "application/x-www-form-urlencoded", "", "nonsense;;"} {
		c.refused(c.send("POST", "/api/notes", `{"content":"x"}`, "Content-Type", contentType), 415)
		c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"x","revision":1}`, "Content-Type", contentType), 415)
	}
	c.is(c.send("POST", "/api/notes", `{"content":"x"}`, "Content-Type", "application/json; charset=utf-8"), 201)
}

func TestSearch(t *testing.T) {
	c := newClient(t, built)
	first := c.create("# Apple pie\n\n#food #sweet")
	second := c.create("# Apple tree\n\n#garden")
	c.create("# Soup\n\n#food")

	ids := func(target string) string {
		var ids []string
		for _, note := range c.list(c.send("GET", target, ""), 200) {
			ids = append(ids, note["id"].(string))
		}
		return strings.Join(ids, ",")
	}
	equal(t, "apple", ids("/api/notes?q=APPLE"), second+","+first)
	equal(t, "food", len(strings.Split(ids("/api/notes?tags=food"), ",")), 2)
	equal(t, "both", ids("/api/notes?tags=food,sweet"), first)
	equal(t, "query and tags", ids("/api/notes?q=apple&tags=garden"), second)
	equal(t, "nothing", ids("/api/notes?q=zzz"), "")
	equal(t, "all", len(strings.Split(ids("/api/notes"), ",")), 3)

	summary := c.list(c.send("GET", "/api/notes?q=pie", ""), 200)[0]
	if _, has := summary["content"]; has {
		t.Error("a summary has content")
	}
	equal(t, "title", summary["title"], any("Apple pie"))
	c.refused(c.send("GET", "/api/notes?tags=-bad", ""), 400)
}

func TestUpdate(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one #a")

	updated := c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two #b","reason":"why","revision":1}`), 200)
	equal(t, "content", updated["content"], any("two #b"))
	equal(t, "revision", updated["revision"], any(2.0))
	equal(t, "tags", strings.Join(toStrings(updated["tags"]), ","), "b")

	removed := c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":2}`), 200)
	equal(t, "removed tags", len(toStrings(removed["tags"])), 0)
	equal(t, "revision", removed["revision"], any(3.0))
}

func TestUpdateWithoutChangeMakesNoRevision(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one #a")
	same := c.is(c.send("PUT", "/api/notes/"+id, `{"content":"one #a","revision":1}`), 200)
	equal(t, "revision", same["revision"], any(1.0))
	equal(t, "revisions", len(c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)), 1)
}

func TestUpdateRepeatedWithStaleRevisionIsOK(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1}`), 200)
	again := c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1}`), 200)
	equal(t, "revision", again["revision"], any(2.0))
	equal(t, "revisions", len(c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)), 2)
}

func TestUpdateRefuses(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two"}`), 400)
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":0}`), 400)
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"  ","revision":1}`), 400)
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two","tags":[],"revision":1}`), 400)
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two","tags":null,"revision":1}`), 400)
	equal(t, "tags message", c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two","tags":["a"],"revision":1}`), 400), tagsMessage)
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":`), 400)
	c.refused(c.send("PUT", "/api/notes/nope", `{"content":"two","revision":1}`), 404)
	equal(t, "content", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["content"], any("one"))
}

func TestTextOfOtherSpacesAloneIsNoContent(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	equal(t, "create", c.refused(c.send("POST", "/api/notes", `{"content":"\u00a0\u2003"}`), 400), "no content")
	equal(t, "write", c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"\u00a0","revision":1}`), 400), "no content")
	c.refused(c.send("PATCH", "/api/notes/"+id, `{"revision":1,"edits":[{"op":"replace","old_text":"one","new_text":"\u00a0"}]}`), 400)
	equal(t, "revision", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["revision"], any(1.0))
}

func TestStaleUpdateIsAConflict(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1}`), 200)

	message := c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"mine","revision":1}`), 409)
	if !strings.Contains(message, "revision 2") || !strings.Contains(message, "from 1") {
		t.Errorf("message = %q", message)
	}
	note := c.is(c.send("GET", "/api/notes/"+id, ""), 200)
	equal(t, "content", note["content"], any("two"))
	equal(t, "revision", note["revision"], any(2.0))
	equal(t, "revisions", len(c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)), 2)
}

func TestUpdateFromAnotherTextIsAConflict(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	hash := c.is(c.send("GET", "/api/notes/"+id, ""), 200)["hash"].(string)
	other := strings.Repeat("0", len(hash))

	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1,"hash":"`+other+`"}`), 409)
	equal(t, "content", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["content"], any("one"))
	updated := c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","revision":1,"hash":"`+hash+`"}`), 200)
	equal(t, "revision", updated["revision"], any(2.0))
}

func TestHistoryAndRevisions(t *testing.T) {
	c := newClient(t, built)
	id := c.create("# One\n\n#a")
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"# Два 🙂\n\n#b","reason":"second","revision":1}`), 200)

	history := c.list(c.send("GET", "/api/notes/"+id+"/revisions", ""), 200)
	equal(t, "count", len(history), 2)
	equal(t, "newest", history[0]["number"], any(2.0))
	equal(t, "reason", history[0]["reason"], any("second"))
	equal(t, "oldest", history[1]["number"], any(1.0))
	equal(t, "length", history[0]["length"], any(11.0))
	if _, has := history[0]["content"]; has {
		t.Error("a revision summary has content")
	}

	first := c.is(c.send("GET", "/api/notes/"+id+"/revisions/1", ""), 200)
	equal(t, "content", first["content"], any("# One\n\n#a"))
	equal(t, "title", first["title"], any("One"))
	equal(t, "tags", strings.Join(toStrings(first["tags"]), ","), "a")
	equal(t, "reason", first["reason"], any("r"))
	equal(t, "source", first["source"], any("web"))
	equal(t, "createdAt", first["createdAt"] != nil, true)
}

func TestNoteHash(t *testing.T) {
	c := newClient(t, built)
	id := c.create("# Один 🙂\n\n#a")
	note := c.is(c.send("GET", "/api/notes/"+id, ""), 200)
	sum := sha256.Sum256([]byte(note["content"].(string)))
	want := hex.EncodeToString(sum[:])
	equal(t, "note hash", note["hash"], any(want))
	list := c.list(c.send("GET", "/api/notes", ""), 200)
	equal(t, "summary hash", list[0]["hash"], any(want))
}

func TestFullHistory(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"two","reason":"second","revision":1}`), 200)

	history := c.list(c.send("GET", "/api/notes/"+id+"/history", ""), 200)
	equal(t, "count", len(history), 2)
	equal(t, "first number", history[0]["number"], any(1.0))
	equal(t, "first content", history[0]["content"], any("one"))
	equal(t, "first reason", history[0]["reason"], any("r"))
	equal(t, "first source", history[0]["source"], any("web"))
	equal(t, "second number", history[1]["number"], any(2.0))
	equal(t, "second content", history[1]["content"], any("two"))
	equal(t, "second reason", history[1]["reason"], any("second"))
	equal(t, "createdAt", history[1]["createdAt"] != nil, true)
	author := history[1]["actor"].(map[string]any)
	equal(t, "author", author["type"], any("user"))
	equal(t, "author id", author["id"], any(c.app.User().ID.String()))
	equal(t, "fields", len(history[1]), 6)
}

func TestFullHistoryNotFound(t *testing.T) {
	c := newClient(t, built)
	c.refused(c.send("GET", "/api/notes/nope/history", ""), 404)
}

// revisionsBody is a body for POST /api/notes/{id}/revisions. Each revision is
// a number and a content; the other fields are the same in all of them.
func revisionsBody(after int, items ...string) string {
	var revisions []map[string]any
	for i, content := range items {
		revisions = append(revisions, map[string]any{
			"number": after + 1 + i, "content": content, "reason": "why",
			"source": "cli", "createdAt": "2026-12-16T10:15:30.000Z",
		})
	}
	body, _ := json.Marshal(map[string]any{"after": after, "revisions": revisions})
	return string(body)
}

func TestAppendRevisions(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")

	note := c.is(c.send("POST", "/api/notes/"+id+"/revisions", revisionsBody(1, "two", "three")), 200)
	equal(t, "revision", note["revision"], any(3.0))
	equal(t, "content", note["content"], any("three"))
	equal(t, "updatedAt", note["updatedAt"], any("2026-12-16T10:15:30.000Z"))

	history := c.list(c.send("GET", "/api/notes/"+id+"/history", ""), 200)
	equal(t, "count", len(history), 3)
	equal(t, "number", history[2]["number"], any(3.0))
	equal(t, "reason", history[2]["reason"], any("why"))
	equal(t, "source", history[2]["source"], any("cli"))
	equal(t, "createdAt", history[2]["createdAt"], any("2026-12-16T10:15:30.000Z"))
}

func TestAppendRevisionsCreatesNote(t *testing.T) {
	c := newClient(t, built)
	note := c.is(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(0, "first #tag", "second #tag")), 201)
	equal(t, "id", note["id"], any("abc234"))
	equal(t, "revision", note["revision"], any(2.0))
	equal(t, "tags", strings.Join(toStrings(note["tags"]), ","), "tag")
	c.is(c.send("GET", "/api/notes/abc234", ""), 200)
}

func TestAppendRevisionsRefuses(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	taken := "/api/notes/" + id + "/revisions"
	for name, tc := range map[string]struct {
		target, body string
		status       int
	}{
		"id taken":        {taken, revisionsBody(0, "x"), 409},
		"after is behind": {taken, revisionsBody(0, "x"), 409},
		"after is ahead":  {taken, revisionsBody(2, "x"), 409},
		"missing note":    {"/api/notes/abc234/revisions", revisionsBody(1, "x"), 409},
		"invalid id":      {"/api/notes/nope/revisions", revisionsBody(0, "x"), 400},
		"no revisions":    {"/api/notes/abc234/revisions", `{"after":0,"revisions":[]}`, 400},
		"numbers skip":    {"/api/notes/abc234/revisions", `{"after":0,"revisions":[{"number":2,"content":"x","source":"cli","createdAt":"2026-12-16T10:15:30.000Z"}]}`, 400},
		"unknown source":  {"/api/notes/abc234/revisions", strings.Replace(revisionsBody(0, "x"), `"cli"`, `"fax"`, 1), 400},
		"bad time":        {"/api/notes/abc234/revisions", strings.Replace(revisionsBody(0, "x"), "2026-12-16T10:15:30.000Z", "yesterday", 1), 400},
		"not JSON":        {"/api/notes/abc234/revisions", `{"after":`, 400},
	} {
		t.Run(name, func(t *testing.T) { c.refused(c.send("POST", tc.target, tc.body), tc.status) })
	}
	equal(t, "note untouched", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["revision"], any(1.0))
	c.refused(c.send("GET", "/api/notes/abc234", ""), 404)
}

func TestNotFound(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	c.refused(c.send("GET", "/api/notes/nope", ""), 404)
	c.refused(c.send("GET", "/api/notes/nope/revisions", ""), 404)
	c.refused(c.send("GET", "/api/notes/nope/revisions/1", ""), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/revisions/2", ""), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/revisions/0", ""), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/revisions/x", ""), 404)
	c.refused(c.send("GET", "/api/nothing", ""), 404)
	c.refused(c.send("GET", "/api", ""), 404)
	c.refused(c.send("GET", "/api/notes/"+id+"/nothing", ""), 404)
	c.refused(c.send("DELETE", "/api/notes/"+id, ""), 405)
}

func TestUnexpectedErrorIsHidden(t *testing.T) {
	// A closed database fails in a way that is not the person's fault.
	c := newClient(t, built)
	c.db.Close()
	equal(t, "message", c.refused(c.send("GET", "/api/notes", ""), 500), "Something went wrong.")
}

func TestHostCheck(t *testing.T) {
	c := newClient(t, built)
	for _, host := range []string{"localhost", "localhost:8080", "LOCALHOST:1", "127.0.0.1:8080", "127.0.0.1", "[::1]:8080", "[::1]", "192.168.1.5:80", "[2001:db8::1]:80"} {
		c.is(c.send("GET", "/api/user", "", "Host", host), 200)
		equal(t, "page at "+host, c.send("GET", "/", "", "Host", host).status, 200)
	}
	for _, host := range []string{"evil.example", "evil.example:8080", "localhost.evil.example", "127.0.0.1.evil.example", "::1", "[fe80::1%eth0]:80", "", "evil.example:80@localhost"} {
		c.refused(c.send("GET", "/api/user", "", "Host", host), 403)
		equal(t, "page at "+host, c.send("GET", "/", "", "Host", host).status, 403)
	}
	// A refused write changes nothing.
	c.refused(c.send("POST", "/api/notes", `{"content":"x"}`, "Host", "evil.example"), 403)
	equal(t, "notes", len(c.list(c.send("GET", "/api/notes", ""), 200)), 0)
}

func TestForeignOriginCanNotWrite(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	body := `{"content":"x","revision":1}`
	c.refused(c.send("POST", "/api/notes", body, "Origin", "http://evil.example"), 403)
	c.refused(c.send("PUT", "/api/notes/"+id, body, "Origin", "http://evil.example"), 403)
	c.refused(c.send("PUT", "/api/notes/"+id, body, "Sec-Fetch-Site", "cross-site"), 403)
	equal(t, "content", c.is(c.send("GET", "/api/notes/"+id, ""), 200)["content"], any("one"))

	// The page itself, and tools without an origin, may write.
	c.is(c.send("PUT", "/api/notes/"+id, body, "Origin", "http://localhost:8080"), 200)
	c.is(c.send("POST", "/api/notes", `{"content":"y"}`, "Sec-Fetch-Site", "same-origin"), 201)
	c.is(c.send("POST", "/api/notes", `{"content":"z"}`), 201)
}

func TestPage(t *testing.T) {
	c := newClient(t, built)
	index := c.send("GET", "/", "")
	equal(t, "status", index.status, 200)
	equal(t, "index", index.body, "<html>page</html>")
	equal(t, "asset", c.send("GET", "/assets/app.js", "").body, "console.log(1)")
	for _, route := range []string{"/notes/abc", "/notes/abc/revisions/2", "/nothing.txt", "/assets/"} {
		res := c.send("GET", route, "")
		if route == "/assets/" {
			equal(t, route, res.status, 404)
			continue
		}
		equal(t, route, res.status, 200)
		equal(t, route, res.body, "<html>page</html>")
	}
	equal(t, "missing asset", c.send("GET", "/assets/gone.js", "").status, 404)
	equal(t, "api is not the page", c.send("GET", "/api/gone", "").header.Get("Content-Type"), "application/json")
}

func TestPageNotBuilt(t *testing.T) {
	c := newClient(t, fstest.MapFS{".gitkeep": {}})
	for _, route := range []string{"/", "/notes/abc"} {
		res := c.send("GET", route, "")
		equal(t, route+" status", res.status, 503)
		equal(t, route+" body", strings.TrimSpace(res.body), "The web page is not built. Run: just install")
	}
	equal(t, "missing asset", c.send("GET", "/assets/gone.js", "").status, 404)
	equal(t, "api", c.send("GET", "/api/user", "").status, 200)
}

func toStrings(value any) []string {
	var out []string
	for _, v := range value.([]any) {
		out = append(out, v.(string))
	}
	return out
}
