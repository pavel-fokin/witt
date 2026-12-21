package server

import (
	"strings"
	"testing"
)

func TestPatchNote(t *testing.T) {
	c := newClient(t, built)
	id := c.create("Title\n\nold #a")
	path := "/api/notes/" + id
	patch := `{"revision":1,"reason":"why","edits":[{"op":"replace","old_text":"old #a","new_text":"new #b"},{"op":"append","text":"end"},{"op":"prepend","text":"Heading"}]}`
	result := c.is(c.send("PATCH", path, patch), 200)
	equal(t, "id", result["id"], any(id))
	equal(t, "revision", result["revision"], any(2.0))
	equal(t, "changed", result["changed"], any(true))
	equal(t, "edits", len(result["edits"].([]any)), 3)
	note := c.is(c.send("GET", path, ""), 200)
	equal(t, "content", note["content"], any("Heading\nTitle\n\nnew #b\nend"))
	equal(t, "hash", result["hash"], note["hash"])
	equal(t, "tags", strings.Join(toStrings(note["tags"]), ","), "b")
	history := c.list(c.send("GET", path+"/revisions", ""), 200)
	equal(t, "history length", len(history), 2)
	equal(t, "reason", history[0]["reason"], any("why"))
	// A repeated patch with an old base cannot append twice.
	c.refused(c.send("PATCH", path, patch), 409)
}

func TestPatchChecksBaseAndIsAtomic(t *testing.T) {
	c := newClient(t, built)
	id := c.create("one")
	path := "/api/notes/" + id
	for _, body := range []string{
		`{"edits":[{"op":"append","text":"two"}]}`,
		`{"revision":1,"edits":[]}`,
		`{"revision":1,"edits":[{"op":"append","text":"two"},{"op":"replace","old_text":"missing","new_text":"x"}]}`,
		`{"revision":1,"edits":[{"op":"replace","old_text":"one","new_text":""}]}`,
		`{"revision":1,"edits":[{"op":"append","text":"two","bad":true}]}`,
		`{"revision":1,"edits":[{"op":"append","text":"two"}],"tags":null}`,
		`{"revision":1,"edits":[{"op":"append","text":"two"}]} junk`,
	} {
		c.refused(c.send("PATCH", path, body), 400)
	}
	c.refused(c.send("PATCH", path, `{"revision":1,"hash":"wrong","edits":[{"op":"append","text":"two"}]}`), 409)
	c.refused(c.send("PATCH", path, `{"revision":2,"edits":[{"op":"replace","old_text":"one","new_text":"one"}]}`), 409)
	result := c.is(c.send("PATCH", path, `{"revision":1,"edits":[{"op":"replace","old_text":"one","new_text":"one"}]}`), 200)
	equal(t, "changed", result["changed"], any(false))
	equal(t, "revision", result["revision"], any(1.0))
	note := c.is(c.send("GET", path, ""), 200)
	equal(t, "content", note["content"], any("one"))
	equal(t, "history length", len(c.list(c.send("GET", path+"/revisions", ""), 200)), 1)
}
