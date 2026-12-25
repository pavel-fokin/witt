package server

import "testing"

func TestSessionDeletesAndRestoresNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token()
	session := c.signUp("alice")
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
	for _, path := range []string{"", "/revisions", "/revisions/1"} {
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

func TestThePersonHasTheTrashAndTheTokenHasNot(t *testing.T) {
	hosted := accountsClient(t, Hosted)
	token := hosted.token()
	id := hosted.is(hosted.send("POST", "/api/notes", `{"content":"kept"}`, token...), 201)["id"].(string)
	hosted.refused(hosted.send("DELETE", "/api/notes/"+id, "", token...), 405)
	hosted.refused(hosted.send("GET", "/api/trash", "", token...), 404)
	hosted.refused(hosted.send("POST", "/api/trash/"+id+"/restore", "", token...), 404)
	equal(t, "notes", len(hosted.list(hosted.send("GET", "/api/notes", "", token...), 200)), 1)

	local := accountsClient(t, Local)
	session := local.signUp("alice")
	for name, c := range map[string]*client{"local": local, "desktop": newClient(t, built)} {
		var headers []string
		if name == "local" {
			headers = session
		}
		id := c.is(c.send("POST", "/api/notes", `{"content":"kept"}`, headers...), 201)["id"].(string)
		equal(t, name+" delete", c.send("DELETE", "/api/notes/"+id, "", headers...).status, 204)
		equal(t, name+" trash", len(c.list(c.send("GET", "/api/trash", "", headers...), 200)), 1)
		c.is(c.send("POST", "/api/trash/"+id+"/restore", "", headers...), 200)
		equal(t, name+" notes", len(c.list(c.send("GET", "/api/notes", "", headers...), 200)), 1)
	}
}

func TestThePersonArchivesNotesAndTheTokenDoesNot(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token()
	id := c.is(c.send("POST", "/api/notes", `{"content":"put away"}`, token...), 201)["id"].(string)
	c.refused(c.send("PUT", "/api/notes/"+id+"/archive", "", token...), 404)

	// The desktop is the person.
	d := newClient(t, built)
	id = d.is(d.send("POST", "/api/notes", `{"content":"put away"}`), 201)["id"].(string)
	before := d.is(d.send("GET", "/api/notes/"+id, ""), 200)
	equal(t, "archived at first", before["archived"], any(false))
	for range 2 {
		note := d.is(d.send("PUT", "/api/notes/"+id+"/archive", ""), 200)
		equal(t, "archived", note["archived"], any(true))
		equal(t, "updatedAt", note["updatedAt"], before["updatedAt"])
		equal(t, "revision", note["revision"], before["revision"])
	}
	equal(t, "notes", len(d.list(d.send("GET", "/api/notes", ""), 200)), 0)
	equal(t, "found by a word", len(d.list(d.send("GET", "/api/notes?q=away", ""), 200)), 1)
	equal(t, "archived notes", len(d.list(d.send("GET", "/api/notes?archived=true", ""), 200)), 1)
	d.refused(d.send("GET", "/api/notes?archived=maybe", ""), 400)
	d.refused(d.send("PUT", "/api/notes/abc234/archive", ""), 404)

	// The person changes it where it is.
	d.is(d.send("PUT", "/api/notes/"+id, `{"content":"changed","revision":1}`), 200)
	// Deleted it is in the trash alone, and restored it is back in the archive.
	equal(t, "delete", d.send("DELETE", "/api/notes/"+id, "").status, 204)
	equal(t, "archived notes after delete", len(d.list(d.send("GET", "/api/notes?archived=true", ""), 200)), 0)
	equal(t, "mark in the trash", d.list(d.send("GET", "/api/trash", ""), 200)[0]["archived"], any(true))
	equal(t, "restored", d.is(d.send("POST", "/api/trash/"+id+"/restore", ""), 200)["archived"], any(true))

	equal(t, "unarchived", d.is(d.send("DELETE", "/api/notes/"+id+"/archive", ""), 200)["archived"], any(false))
	equal(t, "notes at the end", len(d.list(d.send("GET", "/api/notes", ""), 200)), 1)
}
