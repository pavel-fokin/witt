package server

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// two makes a hosted server with a note of anna that she shares with ben.
func two(t *testing.T) (c *client, anna, ben []string, id string) {
	t.Helper()
	c = accountsClient(t, Hosted)
	anna, ben = c.signUp("anna"), c.signUp("ben")
	id = c.is(c.send("POST", "/api/notes", `{"content":"Shopping\n\n- [ ] milk"}`, anna...), 201)["id"].(string)
	c.share(id, "ben", anna, ben)
	return c, anna, ben, id
}

// share invites a person by their username, and accepts as them.
func (c *client) share(id, username string, owner, person []string) {
	c.t.Helper()
	c.is(c.send("POST", "/api/notes/"+id+"/invitations", fmt.Sprintf(`{"username":%q}`, username), owner...), 201)
	waiting := c.list(c.send("GET", "/api/invitations", "", person...), 200)
	c.is(c.send("POST", "/api/invitations/"+waiting[0]["id"].(string)+"/accept", "", person...), 200)
}

// has returns the notes of a person, each with whom it is shared and whether it
// is unread.
func (c *client) has(person []string) string {
	c.t.Helper()
	var all []string
	for _, note := range c.list(c.send("GET", "/api/notes", "", person...), 200) {
		all = append(all, fmt.Sprint(note["id"], " ", note["sharedBy"], " ", note["sharedWith"], " ", note["unread"]))
	}
	return strings.Join(all, ", ")
}

// rawExec changes the database past witt.
func (c *client) rawExec(query string, args ...any) {
	c.t.Helper()
	conn, err := sql.Open("sqlite", c.path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(c.t.Context(), query, args...); err != nil {
		c.t.Fatal(err)
	}
}

func TestBothWriteTheSameNote(t *testing.T) {
	c, anna, ben, id := two(t)
	path := "/api/notes/" + id
	equal(t, "notes of ben", c.has(ben), id+" anna <nil> true")
	equal(t, "notes of anna", c.has(anna), id+" <nil> [ben] <nil>")

	opened := func(who []string, revision int) {
		c.is(c.send("POST", path+"/reads", fmt.Sprintf(`{"revision":%d}`, revision), who...), 204)
	}
	opened(ben, 1)
	equal(t, "once ben has read it", c.has(ben), id+" anna <nil> <nil>")

	base := `"base":"Shopping\n\n- [ ] milk"`
	c.is(c.send("PUT", path, `{"content":"Shopping\n\n- [x] milk",`+base+`}`, ben...), 200)
	equal(t, "after an edit of ben, for anna, who has read nothing before", c.has(anna), id+" <nil> [ben] true")
	// Anna has not seen it, and her own edit does not hide that.
	note := c.is(c.send("PUT", path, `{"content":"Shopping\n\n- [ ] milk\n- [ ] bread",`+base+`}`, anna...), 200)
	equal(t, "both edits", note["content"], any("Shopping\n\n- [x] milk\n- [ ] bread"))
	equal(t, "after her edit", c.has(anna), id+" <nil> [ben] true")
	opened(anna, 3)
	equal(t, "once she has read it", c.has(anna), id+" <nil> [ben] <nil>")
	equal(t, "for ben", c.has(ben), id+" anna <nil> true")

	authors := func(who []string) string {
		var all []string
		for _, revision := range c.list(c.send("GET", path+"/revisions", "", who...), 200) {
			all = append(all, fmt.Sprint(revision["actor"].(map[string]any)["id"], " ", revision["person"]))
		}
		return strings.Join(all, ", ")
	}
	equal(t, "authors for ben", authors(ben), "anna <nil>, <nil> <nil>, anna <nil>")
	equal(t, "authors for anna", authors(anna), "<nil> <nil>, ben <nil>, <nil> <nil>")
	c.is(c.send("GET", path+"/revisions/1", "", ben...), 200)
	sameReads(t, "reads for ben", c.counts(id, ben...), "user  1", "user anna 1")
	sameReads(t, "reads for anna", c.counts(id, anna...), "user  1", "user ben 1")
}

func TestAgentsOfBothAreToldApart(t *testing.T) {
	c, anna, ben, id := two(t)
	_, hers := c.makeToken("claude", anna)
	_, his := c.makeToken("claude", ben)
	for i, who := range [][]string{hers, his} {
		found := c.call("search", `{"query":"shopping"}`, who...)["notes"].([]any)[0].(map[string]any)
		read := c.call("read", fmt.Sprintf(`{"id":%q}`, id), who...)
		for name, note := range map[string]map[string]any{"search": found, "read": read} {
			equal(t, name, fmt.Sprint(note["shared_by"], " ", note["shared_with"]), []string{"<nil> [ben]", "anna <nil>"}[i])
		}
		c.call("patch", fmt.Sprintf(`{"id":%q,"revision":%d,"edits":[{"op":"append","text":"more"}]}`, id, i+1), who...)
	}
	revisions := c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", anna...), 200)
	equal(t, "his agent for anna", fmt.Sprint(revisions[0]["actor"], revisions[0]["person"]), "map[id:claude type:agent]ben")
	equal(t, "her agent for anna", fmt.Sprint(revisions[1]["actor"], revisions[1]["person"]), "map[id:claude type:agent] <nil>")
	history := c.call("history", fmt.Sprintf(`{"id":%q}`, id), his...)["revisions"].([]any)
	equal(t, "his agent for himself", history[0].(map[string]any)["person"], nil)
	equal(t, "her agent for him", history[1].(map[string]any)["person"], any("anna"))
	sameReads(t, "reads", c.counts(id, ben...), "agent claude 1", "agent claude 1")
}

func TestOnlyTheOwnerSaysWhoHasTheNote(t *testing.T) {
	c, anna, ben, id := two(t)
	path := "/api/notes/" + id
	carl := c.signUp("carl")
	carlID, benID, annaID := c.userID("carl").String(), c.userID("ben").String(), c.userID("anna").String()
	c.is(c.send("POST", path+"/invitations", `{"username":"carl"}`, anna...), 201)
	invitation := c.list(c.send("GET", "/api/invitations", "", carl...), 200)[0]
	equal(t, "invitation", fmt.Sprint(invitation["from"], ": ", invitation["title"]), "anna: Shopping")
	waiting := "/invitations/" + invitation["id"].(string)

	// Ben has the note, and decides nothing.
	c.refused(c.send("DELETE", path, "", ben...), 403)
	c.refused(c.send("POST", path+"/invitations", `{"username":"carl"}`, ben...), 403)
	c.refused(c.send("POST", path+"/invitations", `{}`, ben...), 403)
	c.refused(c.send("DELETE", path+waiting, "", ben...), 403)
	c.refused(c.send("DELETE", path+"/members", "", ben...), 403)
	c.refused(c.send("DELETE", path+"/members/"+benID, "", ben...), 403)
	c.refused(c.send("POST", "/api"+waiting+"/accept", "", ben...), 404)
	c.refused(c.send("DELETE", "/api"+waiting, "", ben...), 404)
	equal(t, "what ben sees", strings.TrimSpace(c.send("GET", path+"/sharing", "", ben...).body), `{"owner":"anna","members":[],"invitations":[]}`)

	// Carl is only invited, and has nothing yet.
	for _, request := range [][3]string{
		{"GET", path, ""}, {"GET", path + "/revisions", ""}, {"GET", path + "/revisions/1", ""}, {"GET", path + "/sharing", ""},
		{"GET", path + "/reads", ""}, {"POST", path + "/reads", `{"revision":1}`}, {"DELETE", path, ""},
		{"PUT", path, `{"content":"carl","revision":1}`}, {"PUT", path, `{"content":"carl","base":"x","overwrite":true}`},
		{"PATCH", path, `{"revision":1,"edits":[{"op":"append","text":"carl"}]}`},
		{"POST", path + "/invitations", `{}`}, {"DELETE", path + "/members", ""}, {"POST", path + "/leave", `{}`},
	} {
		c.refused(c.send(request[0], request[1], request[2], carl...), 404)
	}
	equal(t, "notes of carl", c.has(carl), "")

	// Nor does a program of the owner.
	_, token := c.makeToken("claude", anna)
	c.refused(c.send("POST", path+"/invitations", `{"username":"carl"}`, token...), 404)
	c.refused(c.send("GET", path+"/sharing", "", token...), 404)
	c.refused(c.send("GET", "/api/invitations", "", token...), 404)

	for body, status := range map[string]int{`{"username":"anna"}`: 400, `{"username":"nobody"}`: 400, `{"username":"Ben"}`: 409, `{"username":"carl"}`: 201} {
		equal(t, body, c.send("POST", path+"/invitations", body, anna...).status, status)
	}
	equal(t, "invitations after a second one", len(c.list(c.send("GET", "/api/invitations", "", carl...), 200)), 1)
	c.refused(c.send("DELETE", path+"/members/"+carlID, "", anna...), 404)
	c.refused(c.send("DELETE", path+"/members/"+annaID, "", anna...), 404)
	c.is(c.send("DELETE", path+waiting, "", anna...), 204)
	c.refused(c.send("POST", "/api"+waiting+"/accept", "", carl...), 404)
}

func TestTheNoteIsTakenBack(t *testing.T) {
	for name, take := range map[string]func(c *client, anna []string, id string){
		"from one": func(c *client, anna []string, id string) {
			c.is(c.send("DELETE", "/api/notes/"+id+"/members/"+c.userID("ben").String(), "", anna...), 204)
		},
		"from all": func(c *client, anna []string, id string) {
			c.is(c.send("DELETE", "/api/notes/"+id+"/members", "", anna...), 204)
		},
		"with the note": func(c *client, anna []string, id string) {
			c.is(c.send("DELETE", "/api/notes/"+id, "", anna...), 204)
			c.is(c.send("POST", "/api/trash/"+id+"/restore", "", anna...), 200)
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, anna, ben, id := two(t)
			_, token := c.makeToken("claude", ben)
			take(c, anna, id)
			equal(t, "notes of ben", c.has(ben), "")
			equal(t, "notes of anna", strings.Contains(c.has(anna), id+" <nil> <nil>"), true)
			for _, who := range [][]string{ben, token} {
				if message := c.refused(c.send("GET", "/api/notes/"+id, "", who...), 404); !strings.Contains(message, "no longer shared with you") {
					t.Errorf("message = %q, want that the note is no longer shared", message)
				}
				c.refused(c.send("PUT", "/api/notes/"+id, `{"content":"mine","revision":1}`, who...), 404)
			}
			equal(t, "trash of ben", len(c.list(c.send("GET", "/api/trash", "", ben...), 200)), 0)
			c.refused(c.send("POST", "/api/trash/"+id+"/restore", "", ben...), 404)
			// Again shared, it is there again.
			c.share(id, "ben", anna, ben)
			equal(t, "notes of ben, again shared", strings.HasPrefix(c.has(ben), id+" anna"), true)
		})
	}
}

func TestLeaving(t *testing.T) {
	c, anna, ben, id := two(t)
	path := "/api/notes/" + id + "/leave"
	c.refused(c.send("POST", path, `{}`, anna...), 400)
	kept := c.is(c.send("POST", path, `{"copy":true}`, ben...), 201)
	equal(t, "the copy", kept["content"], any("Shopping\n\n- [ ] milk"))
	equal(t, "notes of ben", c.has(ben), kept["id"].(string)+" <nil> <nil> <nil>")
	equal(t, "notes of anna", c.has(anna), id+" <nil> <nil> <nil>")
	if message := c.refused(c.send("GET", "/api/notes/"+id, "", ben...), 404); strings.Contains(message, "no longer") {
		t.Errorf("message = %q, and ben knows that they have left", message)
	}
	c.refused(c.send("POST", path, `{}`, ben...), 404)
}

func TestInvitationByLink(t *testing.T) {
	c := accountsClient(t, Hosted)
	anna, ben := c.signUp("anna"), c.signUp("ben")
	// accept presses the button of the page that somebody has opened by a link.
	accept := func(link string, session []string) response {
		user := c.is(c.send("GET", "/api/user", "", session...), 200)["id"].(string)
		return c.post(link, url.Values{"user": {user}}, session...)
	}
	id := c.is(c.send("POST", "/api/notes", `{"content":"A secret title"}`, anna...), 201)["id"].(string)
	link := c.is(c.send("POST", "/api/notes/"+id+"/invitations", `{}`, anna...), 201)["link"].(string)

	// To look takes nothing, and tells only who shares.
	for _, who := range [][]string{nil, ben, ben} {
		res := c.send("GET", link, "", who...)
		equal(t, "status", res.status, 200)
		if !strings.Contains(res.body, "anna shares a note with you") || strings.Contains(res.body, "secret") {
			t.Errorf("page = %s", res.body)
		}
	}
	equal(t, "notes of ben", c.has(ben), "")
	equal(t, "by its owner", accept(link, anna).status, 409)

	// Somebody new makes an account on the way, and comes back to the link.
	query := "?invite=" + strings.TrimPrefix(link, "/invite/")
	equal(t, "without a session", c.post(link, nil).header.Get("Location"), "/login"+query)
	if page := c.send("GET", "/login"+query, "").body; !strings.Contains(page, `href="/signup`+query) || !strings.Contains(page, `action="/login`+query) {
		t.Errorf("the forms lose the invitation: %s", page)
	}
	res := c.form("/signup"+query, "carl", loginPassword)
	equal(t, "after the sign-up", res.header.Get("Location"), link)
	carl := c.session(res, nil)
	// The page may be from before a sign-in to another account.
	asBen := url.Values{"user": {c.is(c.send("GET", "/api/user", "", ben...), 200)["id"].(string)}}
	equal(t, "pressed as ben", c.post(link, asBen, carl...).header.Get("Location"), link)
	equal(t, "notes of carl", c.has(carl), "")
	equal(t, "after accepting", accept(link, carl).header.Get("Location"), "/notes/"+id)
	equal(t, "notes of carl", c.has(carl), id+" anna <nil> true")
	equal(t, "a second time", accept(link, ben).status, 404)
	equal(t, "looking later", c.send("GET", link, "").status, 404)

	// A link does not last, and cannot send anybody elsewhere.
	old := c.is(c.send("POST", "/api/notes/"+id+"/invitations", `{}`, anna...), 201)["link"].(string)
	c.rawExec("UPDATE invitations SET expires_at = ?", time.Now().Add(-time.Minute).UTC().Format(timeFormat))
	equal(t, "an old link", accept(old, ben).status, 404)
	equal(t, "another address", c.form("/login?invite=//example.com", "ben", loginPassword).header.Get("Location"), "/")
}

func TestANoteWithAnIDThatThePersonHas(t *testing.T) {
	c := accountsClient(t, Hosted)
	anna, ben := c.signUp("anna"), c.signUp("ben")
	id := c.is(c.send("POST", "/api/notes", `{"content":"hers"}`, anna...), 201)["id"].(string)
	own := c.is(c.send("POST", "/api/notes", `{"content":"his"}`, ben...), 201)["id"].(string)
	c.rawExec("UPDATE notes SET short_id = ? WHERE short_id = ?", id, own)
	c.is(c.send("DELETE", "/api/notes/"+id, "", ben...), 204)
	c.is(c.send("POST", "/api/notes/"+id+"/invitations", `{"username":"ben"}`, anna...), 201)
	waiting := c.list(c.send("GET", "/api/invitations", "", ben...), 200)[0]["id"].(string)
	if message := c.refused(c.send("POST", "/api/invitations/"+waiting+"/accept", "", ben...), 409); !strings.Contains(message, id) {
		t.Errorf("message = %q, want it to name %s", message, id)
	}
	equal(t, "the invitation stays", len(c.list(c.send("GET", "/api/invitations", "", ben...), 200)), 1)
	c.is(c.send("DELETE", "/api/invitations/"+waiting, "", ben...), 204)
	equal(t, "until it is declined", len(c.list(c.send("GET", "/api/invitations", "", ben...), 200)), 0)
}

func TestSharingIsChangedOnlyOnTheHostedServer(t *testing.T) {
	local := accountsClient(t, Local)
	anna := local.signUp("anna")
	desktop := newClient(t, built)
	for c, who := range map[*client][]string{local: anna, desktop: nil} {
		id := c.is(c.send("POST", "/api/notes", `{"content":"one"}`, who...), 201)["id"].(string)
		equal(t, "sharing", c.is(c.send("GET", "/api/user", "", who...), 200)["sharing"], any(false))
		c.is(c.send("GET", "/api/notes/"+id+"/sharing", "", who...), 200)
		c.refused(c.send("POST", "/api/notes/"+id+"/invitations", `{}`, who...), 404)
	}
}
