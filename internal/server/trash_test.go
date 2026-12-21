package server

import "testing"

func TestSessionDeletesAndRestoresNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token()
	session := c.signUp("alice")
	equal(t, "trash in /api/user", c.is(c.send("GET", "/api/user", "", session...), 200)["trash"], any(true))
	equal(t, "sign-out in /api/user", c.is(c.send("GET", "/api/user", "", session...), 200)["signOut"], any(true))

	id := c.is(c.send("POST", "/api/notes", `{"content":"Проверка sync"}`, session...), 201)["id"].(string)
	other := c.is(c.send("POST", "/api/notes", `{"content":"stays"}`, session...), 201)["id"].(string)
	res := c.send("DELETE", "/api/notes/"+id, "", session...)
	equal(t, "delete status", res.status, 204)
	equal(t, "delete body", res.body, "")

	// Hidden everywhere, for the session. The token is another user's.
	notes := c.list(c.send("GET", "/api/notes", "", session...), 200)
	equal(t, "notes after delete", len(notes), 1)
	equal(t, "the note left", notes[0]["id"], any(other))
	for _, path := range []string{"", "/revisions", "/history", "/revisions/1"} {
		c.refused(c.send("GET", "/api/notes/"+id+path, "", session...), 404)
	}
	c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"new","revision":1}`, session...), 404)
	c.refused(c.send("PATCH", "/api/notes/"+id, `{"edits":[{"op":"append","text":"new"}],"revision":1}`, session...), 404)
	equal(t, "the token's notes", len(c.list(c.send("GET", "/api/notes", "", token...), 200)), 0)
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

func TestTokenAPILocalServerAndDesktopHaveNoTrash(t *testing.T) {
	hosted := accountsClient(t, Hosted)
	token := hosted.token()
	id := hosted.is(hosted.send("POST", "/api/notes", `{"content":"kept"}`, token...), 201)["id"].(string)
	equal(t, "trash in /api/user with the token", hosted.is(hosted.send("GET", "/api/user", "", token...), 200)["trash"], any(false))
	hosted.refused(hosted.send("DELETE", "/api/notes/"+id, "", token...), 405)
	hosted.refused(hosted.send("GET", "/api/trash", "", token...), 404)
	hosted.refused(hosted.send("POST", "/api/trash/"+id+"/restore", "", token...), 404)
	equal(t, "notes", len(hosted.list(hosted.send("GET", "/api/notes", "", token...), 200)), 1)

	// A session on the local server has none either, nor does the desktop.
	local := accountsClient(t, Local)
	session := local.signUp("alice")
	desktop := newClient(t, built)
	for name, c := range map[string]*client{"local": local, "desktop": desktop} {
		var headers []string
		if c == local {
			headers = session
		}
		id := c.is(c.send("POST", "/api/notes", `{"content":"kept"}`, headers...), 201)["id"].(string)
		equal(t, name+" trash flag", c.is(c.send("GET", "/api/user", "", headers...), 200)["trash"], any(false))
		c.refused(c.send("DELETE", "/api/notes/"+id, "", headers...), 405)
		c.refused(c.send("GET", "/api/trash", "", headers...), 404)
		c.refused(c.send("POST", "/api/trash/"+id+"/restore", "", headers...), 404)
		equal(t, name+" notes", len(c.list(c.send("GET", "/api/notes", "", headers...), 200)), 1)
	}
}

func TestListCanIncludeDeletedNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	session := c.signUp("alice")
	gone := c.is(c.send("POST", "/api/notes", `{"content":"gone"}`, session...), 201)["id"].(string)
	kept := c.is(c.send("POST", "/api/notes", `{"content":"kept"}`, session...), 201)["id"].(string)
	c.is(c.send("DELETE", "/api/notes/"+gone, "", session...), 204)

	// Without the parameter the summaries are as they were.
	plain := c.list(c.send("GET", "/api/notes", "", session...), 200)
	equal(t, "plain list", len(plain), 1)
	if _, has := plain[0]["deletedAt"]; has {
		t.Errorf("plain summary has deletedAt: %v", plain[0])
	}

	all := c.list(c.send("GET", "/api/notes?deleted=include", "", session...), 200)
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
	c.refused(c.send("GET", "/api/notes?deleted=only", "", session...), 400)
}
