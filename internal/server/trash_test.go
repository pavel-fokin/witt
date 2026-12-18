package server

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
)

// token is the headers of a hosted client with the API token.
var token = []string{"Host", loginHost, "Authorization", "Bearer " + testToken}

// signIn returns the headers of a signed-in session of a hosted client.
func signIn(t *testing.T, c *client) []string {
	t.Helper()
	body := url.Values{"username": {"owner"}, "password": {loginPassword}}.Encode()
	res := c.send("POST", "/login", body, "Host", loginHost, "Content-Type", "application/x-www-form-urlencoded")
	cookie, err := http.ParseSetCookie(res.header.Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	return []string{"Host", loginHost, "Cookie", cookie.Name + "=" + cookie.Value}
}

func TestSessionDeletesAndRestoresNotes(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, testToken)
	session := signIn(t, c)
	equal(t, "trash in /api/user", c.is(c.send("GET", "/api/user", "", session...), 200)["trash"], any(true))

	id := c.is(c.send("POST", "/api/notes", `{"content":"Проверка sync"}`, session...), 201)["id"].(string)
	other := c.is(c.send("POST", "/api/notes", `{"content":"stays"}`, session...), 201)["id"].(string)
	res := c.send("DELETE", "/api/notes/"+id, "", session...)
	equal(t, "delete status", res.status, 204)
	equal(t, "delete body", res.body, "")

	// Hidden everywhere, for the session and for the token.
	for _, headers := range [][]string{session, token} {
		notes := c.list(c.send("GET", "/api/notes", "", headers...), 200)
		equal(t, "notes after delete", len(notes), 1)
		equal(t, "the note left", notes[0]["id"], any(other))
		for _, path := range []string{"", "/revisions", "/history", "/revisions/1"} {
			c.refused(c.send("GET", "/api/notes/"+id+path, "", headers...), 404)
		}
		c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"new","revision":1}`, headers...), 404)
	}
	c.refused(c.send("DELETE", "/api/notes/"+id, "", session...), 404)
	c.refused(c.send("DELETE", "/api/notes/abc234", "", session...), 404)

	trash := c.list(c.send("GET", "/api/trash", "", session...), 200)
	equal(t, "trash size", len(trash), 1)
	equal(t, "trash id", trash[0]["id"], any(id))
	equal(t, "trash title", trash[0]["title"], any("Проверка sync"))
	if trash[0]["deletedAt"] == nil || trash[0]["deletedAt"] == "" {
		t.Errorf("deletedAt = %v, want a time", trash[0]["deletedAt"])
	}

	c.refused(c.send("POST", "/api/trash/"+other+"/restore", "", session...), 404)
	restored := c.is(c.send("POST", "/api/trash/"+id+"/restore", "", session...), 200)
	equal(t, "restored id", restored["id"], any(id))
	equal(t, "restored content", restored["content"], any("Проверка sync"))
	equal(t, "trash after restore", len(c.list(c.send("GET", "/api/trash", "", session...), 200)), 0)
	equal(t, "notes after restore", len(c.list(c.send("GET", "/api/notes", "", session...), 200)), 2)
	c.refused(c.send("POST", "/api/trash/"+id+"/restore", "", session...), 404)
}

func TestTokenAPIAndLocalServerHaveNoTrash(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, testToken)
	id := c.is(c.send("POST", "/api/notes", `{"content":"kept"}`, token...), 201)["id"].(string)
	equal(t, "trash in /api/user with the token", c.is(c.send("GET", "/api/user", "", token...), 200)["trash"], any(false))
	c.refused(c.send("DELETE", "/api/notes/"+id, "", token...), 405)
	c.refused(c.send("GET", "/api/trash", "", token...), 404)
	c.refused(c.send("POST", "/api/trash/"+id+"/restore", "", token...), 404)
	equal(t, "notes", len(c.list(c.send("GET", "/api/notes", "", token...), 200)), 1)

	local := newClient(t, built)
	id = local.create("kept")
	equal(t, "trash in the local /api/user", local.is(local.send("GET", "/api/user", ""), 200)["trash"], any(false))
	local.refused(local.send("DELETE", "/api/notes/"+id, ""), 405)
	local.refused(local.send("GET", "/api/trash", ""), 404)
	local.refused(local.send("POST", "/api/trash/"+id+"/restore", ""), 404)
	equal(t, "local notes", len(local.list(local.send("GET", "/api/notes", ""), 200)), 1)
}

func TestListCanIncludeDeletedNotes(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, testToken)
	session := signIn(t, c)
	gone := c.is(c.send("POST", "/api/notes", `{"content":"gone"}`, session...), 201)["id"].(string)
	kept := c.is(c.send("POST", "/api/notes", `{"content":"kept"}`, session...), 201)["id"].(string)
	c.is(c.send("DELETE", "/api/notes/"+gone, "", session...), 204)

	// Without the parameter the summaries are as they were.
	plain := c.list(c.send("GET", "/api/notes", "", token...), 200)
	equal(t, "plain list", len(plain), 1)
	if _, has := plain[0]["deletedAt"]; has {
		t.Errorf("plain summary has deletedAt: %v", plain[0])
	}

	all := c.list(c.send("GET", "/api/notes?deleted=include", "", token...), 200)
	equal(t, "list with deleted", len(all), 2)
	for _, n := range all {
		switch n["id"] {
		case gone:
			if n["deletedAt"] == nil {
				t.Errorf("deleted note has no deletedAt: %v", n)
			}
		case kept:
			equal(t, "live deletedAt", n["deletedAt"], nil)
		default:
			t.Errorf("unexpected note %v", n)
		}
	}
	c.refused(c.send("GET", "/api/notes?deleted=only", "", token...), 400)
}
