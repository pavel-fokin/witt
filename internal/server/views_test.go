package server

import (
	"fmt"
	"testing"
)

func (c *client) views(headers ...string) string {
	c.t.Helper()
	text := ""
	for _, view := range c.list(c.send("GET", "/api/views", "", headers...), 200) {
		text += fmt.Sprintf("%v %v; ", view["name"], view["tags"])
	}
	return text
}

func TestViewsAreSavedRenamedDeletedAndBroughtBack(t *testing.T) {
	c := newClient(t, built)
	equal(t, "views at first", c.views(), "")
	made := c.is(c.send("POST", "/api/views", `{"name":" Work ","tags":["witt","Idea"]}`), 201)
	equal(t, "name", made["name"], any("Work"))
	work := "/api/views/" + made["id"].(string)
	skills := "/api/views/" + c.is(c.send("POST", "/api/views", `{"name":"Навыки","tags":["skill"]}`), 201)["id"].(string)
	equal(t, "views", c.views(), "Work [witt idea]; Навыки [skill]; ")

	c.is(c.send("PUT", work, `{"name":"Ideas","tags":["witt","idea"]}`), 200)
	equal(t, "views after a rename", c.views(), "Ideas [witt idea]; Навыки [skill]; ")

	equal(t, "delete", c.send("DELETE", work, "").status, 204)
	equal(t, "delete again", c.send("DELETE", work, "").status, 204)
	equal(t, "views after a deletion", c.views(), "Навыки [skill]; ")
	// Back in its place.
	c.is(c.send("PUT", work, `{"name":"Ideas","tags":["witt","idea"]}`), 200)
	equal(t, "views after an undo", c.views(), "Ideas [witt idea]; Навыки [skill]; ")

	// A name is taken in any case, but not by the view itself or a deleted one.
	c.refused(c.send("POST", "/api/views", `{"name":"НАВЫКИ","tags":["other"]}`), 409)
	c.refused(c.send("PUT", work, `{"name":"навыки","tags":["witt"]}`), 409)
	c.is(c.send("PUT", work, `{"name":"IDEAS","tags":["witt"]}`), 200)
	c.send("DELETE", skills, "")
	c.is(c.send("POST", "/api/views", `{"name":"навыки","tags":["other"]}`), 201)
	c.refused(c.send("PUT", skills, `{"name":"Навыки","tags":["skill"]}`), 409)
	equal(t, "views at the end", c.views(), "IDEAS [witt]; навыки [other]; ")
}

func TestViewsThatAreRefused(t *testing.T) {
	c := newClient(t, built)
	for _, body := range []string{`{"tags":["a"]}`, `{"name":"  ","tags":["a"]}`, `{"name":"a"}`, `{"name":"a","tags":["b c"]}`, `{`} {
		c.refused(c.send("POST", "/api/views", body), 400)
	}
	for _, id := range []string{"none", "0198f0c2-7d1e-7c3a-9a55-0f6f3c1b2a90"} {
		c.refused(c.send("PUT", "/api/views/"+id, `{"name":"a","tags":["a"]}`), 404)
		c.refused(c.send("DELETE", "/api/views/"+id, ""), 404)
	}
	equal(t, "views", c.views(), "")
}

func TestViewsAreThoseOfThePerson(t *testing.T) {
	c := accountsClient(t, Hosted)
	token, alice, bob := c.token(), c.signUp("alice"), c.signUp("bob")
	id := c.is(c.send("POST", "/api/views", `{"name":"Work","tags":["witt"]}`, alice...), 201)["id"].(string)
	equal(t, "of the other", c.views(bob...), "")
	c.refused(c.send("DELETE", "/api/views/"+id, "", bob...), 404)
	c.refused(c.send("GET", "/api/views", "", token...), 404)
	equal(t, "of the person", c.views(alice...), "Work [witt]; ")
}
