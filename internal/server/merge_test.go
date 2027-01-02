package server

import (
	"strings"
	"testing"
)

func TestAnEditOfThePageKeepsWhatWasChangedMeanwhile(t *testing.T) {
	c := accountsClient(t, Local)
	session := c.signUp("alice", "RemoteAddr", "127.0.0.1:1000")
	token := c.token()
	id := c.is(c.send("POST", "/api/notes", `{"content":"- [ ] milk\n- [ ] bread"}`, session...), 201)["id"].(string)
	path := "/api/notes/" + id
	c.is(c.send("PUT", path, `{"content":"- [x] milk\n- [ ] bread","revision":1}`, token...), 200)

	// Without the base it is a conflict, and with it too for a program.
	c.refused(c.send("PUT", path, `{"content":"- [ ] milk\n- [x] bread","revision":1}`, session...), 409)
	c.refused(c.send("PUT", path, `{"content":"- [ ] milk\n- [x] bread","revision":1,"base":"- [ ] milk\n- [ ] bread"}`, token...), 409)
	c.refused(c.send("PUT", path, `{"content":"- [ ] milk\n- [x] bread","base":"- [ ] milk\n- [ ] bread"}`, token...), 400)

	note := c.is(c.send("PUT", path, `{"content":"- [ ] milk\n- [x] bread","base":"- [ ] milk\n- [ ] bread"}`, session...), 200)
	equal(t, "content", note["content"], any("- [x] milk\n- [x] bread"))
	equal(t, "revision", note["revision"], any(3.0))

	c.refused(c.send("PUT", path, `{"content":"- [ ] oat milk\n- [ ] bread","base":"- [ ] soy milk\n- [ ] bread"}`, session...), 409)
	equal(t, "revision after a conflict", c.is(c.send("GET", path, "", session...), 200)["revision"], any(3.0))

	// The last one stays if it asks for that, and not if it is a program.
	c.refused(c.send("PUT", path, `{"content":"- [ ] oat milk\n- [ ] bread","revision":1,"base":"- [ ] soy milk\n- [ ] bread","overwrite":true}`, token...), 409)
	note = c.is(c.send("PUT", path, `{"content":"- [ ] oat milk\n- [ ] bread","base":"- [ ] soy milk\n- [ ] bread","overwrite":true}`, session...), 200)
	equal(t, "content of the last one", note["content"], any("- [ ] oat milk\n- [x] bread"))
}

func TestAnEditThatIsSentAgainIsMadeOnce(t *testing.T) {
	c := accountsClient(t, Local)
	session := c.signUp("alice", "RemoteAddr", "127.0.0.1:1000")
	token := c.token()
	id := c.is(c.send("POST", "/api/notes", `{"content":"price 1"}`, session...), 201)["id"].(string)
	other := c.is(c.send("POST", "/api/notes", `{"content":"other"}`, session...), 201)["id"].(string)
	const edit = `{"content":"price 2","base":"price 1","overwrite":true,"id":"0198f0c2-7d1e-7c3a-8a55-0f6f3c1b2a90"}`
	equal(t, "revision", c.is(c.send("PUT", "/api/notes/"+id, edit, session...), 200)["revision"], any(2.0))
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"price 3","revision":2}`, token...), 200)
	note := c.is(c.send("PUT", "/api/notes/"+id, edit, session...), 200)
	equal(t, "content", note["content"], any("price 3"))
	equal(t, "revision", note["revision"], any(3.0))
	c.refused(c.send("PUT", "/api/notes/"+other, edit, session...), 400)

	// Also one that found its text there.
	const same = `{"content":"price 3","base":"price 1","overwrite":true,"id":"0198f0c2-7d1e-7c3a-8a55-0f6f3c1b2a91"}`
	equal(t, "revision", c.is(c.send("PUT", "/api/notes/"+id, same, session...), 200)["revision"], any(3.0))
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"price 4","revision":3}`, token...), 200)
	equal(t, "content", c.is(c.send("PUT", "/api/notes/"+id, same, session...), 200)["content"], any("price 4"))

	// But not one that was refused.
	const refused = `{"content":"price 5","revision":1,"id":"0198f0c2-7d1e-7c3a-8a55-0f6f3c1b2a92"}`
	c.refused(c.send("PUT", "/api/notes/"+id, refused, session...), 409)
	equal(t, "content", c.is(c.send("PUT", "/api/notes/"+id, strings.Replace(refused, `"revision":1`, `"base":"price 4"`, 1), session...), 200)["content"], any("price 5"))
}

func TestThePageOfAnotherAccountChangesNothing(t *testing.T) {
	c := accountsClient(t, Local)
	alice := c.signUp("alice", "RemoteAddr", "127.0.0.1:1000")
	id := c.is(c.send("GET", "/api/user", "", alice...), 200)["id"].(string)
	bob := c.signUp("bob", "RemoteAddr", "127.0.0.1:1000")
	c.is(c.send("POST", "/api/notes", `{"content":"of alice"}`, append(alice, "Witt-Account", id)...), 201)
	c.refused(c.send("POST", "/api/notes", `{"content":"of alice"}`, append(bob, "Witt-Account", id)...), 401)
	c.refused(c.send("GET", "/api/notes?q=x", "", append(bob, "Witt-Account", id)...), 401)
}
