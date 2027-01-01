package server

import "testing"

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
