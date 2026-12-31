package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pavel-fokin/witt/internal/app"
)

// postMCP sends a body to the MCP server, with the Accept header that it needs.
func (c *client) postMCP(body string, headers ...string) response {
	c.t.Helper()
	return c.send("POST", "/mcp", body, append([]string{"Accept", "application/json, text/event-stream"}, headers...)...)
}

// mcp calls a method of the MCP server and returns the result.
func (c *client) mcp(method, params string, headers ...string) map[string]any {
	c.t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params)
	answer := c.is(c.postMCP(body, headers...), 200)
	result, ok := answer["result"].(map[string]any)
	if !ok {
		c.t.Fatalf("%s: %v", method, answer)
	}
	return result
}

// call runs a tool and returns what it gives.
func (c *client) call(tool, args string, headers ...string) map[string]any {
	c.t.Helper()
	result := c.mcp("tools/call", fmt.Sprintf(`{"name":%q,"arguments":%s}`, tool, args), headers...)
	if result["isError"] == true {
		c.t.Fatalf("%s: %v", tool, result["content"])
	}
	return result["structuredContent"].(map[string]any)
}

// callFails runs a tool that must fail and returns the message.
func (c *client) callFails(tool, args string, headers ...string) string {
	c.t.Helper()
	result := c.mcp("tools/call", fmt.Sprintf(`{"name":%q,"arguments":%s}`, tool, args), headers...)
	if result["isError"] != true {
		c.t.Fatalf("%s %s: %v, want an error", tool, args, result)
	}
	return result["content"].([]any)[0].(map[string]any)["text"].(string)
}

func text(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestMCPSaysWhatItIs(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	info := c.mcp("initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`, claude...)
	equal(t, "instructions", info["instructions"], any(mcpInstructions))
	equal(t, "capabilities", text(t, info["capabilities"]), `{"tools":{}}`)

	hints := map[string]string{}
	for _, item := range c.mcp("tools/list", `{}`, claude...)["tools"].([]any) {
		tool := item.(map[string]any)
		a := tool["annotations"].(map[string]any)
		hints[tool["name"].(string)] = fmt.Sprint(a["readOnlyHint"], a["destructiveHint"], a["openWorldHint"])
	}
	equal(t, "tools", text(t, hints), text(t, map[string]string{
		"search": "true <nil> false", "read": "true <nil> false", "history": "true <nil> false",
		"create": "false false false", "patch": "false true false", "write": "false true false",
	}))
}

func TestMCPNoteFromMakingToItsHistory(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	_, claude := c.makeToken("claude", alice)

	made := c.call("create", `{"content":"Plan\n\nBuy bread #food"}`, claude...)
	id := made["id"].(string)
	equal(t, "made", text(t, made), `{"id":"`+id+`","revision":1}`)
	patched := c.call("patch", `{"id":"`+id+`","revision":1,"reason":"more","edits":[
		{"op":"replace","old_text":"bread","new_text":"milk"},{"op":"append","text":"Call Ann"}]}`, claude...)
	equal(t, "patched", text(t, patched), `{"id":"`+id+`","revision":2}`)
	equal(t, "read", text(t, c.call("read", `{"id":"witt://notes/`+id+`"}`, claude...)),
		`{"content":"Plan\n\nBuy milk #food\nCall Ann","id":"`+id+`","revision":2}`)
	c.call("write", `{"id":"`+id+`","revision":2,"content":"New plan"}`, claude...)
	equal(t, "old text", c.call("read", `{"id":"`+id+`","revision":1}`, claude...)["content"], any("Plan\n\nBuy bread #food"))

	revisions := c.call("history", `{"id":"`+id+`"}`, claude...)["revisions"].([]any)
	equal(t, "revisions", len(revisions), 3)
	second := revisions[1].(map[string]any)
	if time, _ := second["time"].(string); time == "" {
		t.Error("the revision has no time")
	}
	delete(second, "time")
	equal(t, "second", text(t, second), `{"author":{"id":"claude","type":"agent"},"reason":"more","revision":2}`)
	sameReads(t, "reads", c.reads(c.userID("alice"), id), "api agent claude 2", "api agent claude 1")
}

func TestMCPSearch(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	equal(t, "nothing", text(t, c.call("search", `{}`, claude...)), `{"notes":[]}`)
	bread := c.call("create", `{"content":"Bread\n\nRye and water #food #idea"}`, claude...)["id"].(string)
	c.call("create", `{"content":"Soup #food"}`, claude...)

	equal(t, "all", len(c.call("search", `{}`, claude...)["notes"].([]any)), 2)
	want := `{"notes":[{"excerpt":"Rye and water #food #idea","id":"` + bread + `","tags":["food","idea"],"title":"Bread"}]}`
	equal(t, "by a word", text(t, c.call("search", `{"query":"water"}`, claude...)), want)
	tagged := c.call("search", `{"tags":["food","idea"]}`, claude...)["notes"].([]any)
	equal(t, "by tags", len(tagged), 1)
	c.callFails("search", `{"tags":["a b"]}`, claude...)
}

func TestMCPRefusesAndChangesNothing(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	id := c.call("create", `{"content":"one one"}`, claude...)["id"].(string)
	for _, test := range []struct{ tool, args, message string }{
		{"read", `{"id":"abc234"}`, "no note"},
		{"read", `{"id":"` + id + `","revision":2}`, "no revision 2"},
		{"read", `{"id":"` + id + `","revision":-1}`, "no revision -1"},
		{"history", `{"id":"abc234"}`, "no note"},
		{"create", `{"content":" "}`, "content"},
		{"create", `{"content":"two","tags":["a"]}`, "tags"},
		{"create", "{\"content\":\"broken \xff\"}", "UTF-8"},
		{"write", `{"id":"` + id + `","revision":0,"content":"two"}`, "revision"},
		{"write", `{"id":"` + id + `","content":"two"}`, "revision"},
		{"write", `{"id":"` + id + `","revision":2,"content":"two"}`, "at revision 1"},
		{"patch", `{"id":"` + id + `","revision":0,"edits":[{"op":"append","text":"two"}]}`, "revision"},
		{"patch", `{"id":"` + id + `","revision":2,"edits":[{"op":"append","text":"two"}]}`, "at revision 1"},
		{"patch", `{"id":"` + id + `","revision":1,"edits":[]}`, "at least one edit"},
		{"patch", `{"id":"` + id + `","revision":1,"edits":[{"op":"append","text":"two"},{"op":"replace","old_text":"one","new_text":""}]}`, "Edit 2"},
	} {
		if message := c.callFails(test.tool, test.args, claude...); !strings.Contains(message, test.message) {
			t.Errorf("%s %s: %q, want %q in it", test.tool, test.args, message, test.message)
		}
	}
	equal(t, "note", text(t, c.call("read", `{"id":"`+id+`"}`, claude...)), `{"content":"one one","id":"`+id+`","revision":1}`)
	equal(t, "notes", len(c.call("search", `{}`, claude...)["notes"].([]any)), 1)
}

func TestMCPTextIsNotEscaped(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	id := c.call("create", `{"content":"a -> b & <c>"}`, claude...)["id"].(string)
	result := c.mcp("tools/call", `{"name":"read","arguments":{"id":"`+id+`"}}`, claude...)
	equal(t, "text", result["content"].([]any)[0].(map[string]any)["text"], any(`{"id":"`+id+`","revision":1,"content":"a -> b & <c>"}`))
	equal(t, "structured", result["structuredContent"].(map[string]any)["content"], any("a -> b & <c>"))
}

func TestMCPRefusesABatch(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	c.refused(c.postMCP("["+ping+"]", claude...), 400)
	c.refused(c.postMCP(" \n["+ping+","+ping+"]", claude...), 400)
	c.is(c.postMCP(" \n"+ping, claude...), 200)
	equal(t, "no body", c.postMCP("", append(claude, "Content-Type", "application/json")...).status, 400)
}

func TestMCPToolThatPanicsDoesNotStopTheServer(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	addTool(server, "broken", "", nil, func(context.Context, *app.App, struct{}) (savedNote, error) { panic("broken") })
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	c := newClient(t, built)
	c.handler = serveWith(handler, c.app)
	equal(t, "message", c.callFails("broken", `{}`), "Something went wrong.")
}

func TestMCPNeedsAToken(t *testing.T) {
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for name, mode := range map[string]Mode{"local": Local, "hosted": Hosted} {
		t.Run(name, func(t *testing.T) {
			c := accountsClient(t, mode)
			alice := c.signUp("alice")
			id, claude := c.makeToken("claude", alice)
			c.is(c.postMCP(ping, claude...), 200)
			c.refused(c.postMCP(ping), 401)
			c.refused(c.postMCP(ping, alice...), 401)
			c.refused(c.postMCP(ping, "Authorization", "Bearer wrong"), 401)
			c.is(c.send("DELETE", "/api/tokens/"+id, "", alice...), 204)
			c.refused(c.postMCP(ping, claude...), 401)
		})
	}
	desktop := newClient(t, built)
	equal(t, "desktop", desktop.postMCP(ping).status, 405)
}

func TestMCPSeesOnlyTheNotesOfItsUser(t *testing.T) {
	c := accountsClient(t, Hosted)
	_, hers := c.makeToken("claude", c.signUp("alice"))
	_, his := c.makeToken("claude", c.signUp("bob"))
	id := c.call("create", `{"content":"hers"}`, hers...)["id"].(string)
	equal(t, "his notes", text(t, c.call("search", `{}`, his...)), `{"notes":[]}`)
	for tool, args := range map[string]string{
		"read":    `{"id":"` + id + `"}`,
		"history": `{"id":"` + id + `"}`,
		"write":   `{"id":"` + id + `","revision":1,"content":"his"}`,
		"patch":   `{"id":"` + id + `","revision":1,"edits":[{"op":"append","text":"his"}]}`,
	} {
		if message := c.callFails(tool, args, his...); !strings.Contains(message, "no note") {
			t.Errorf("%s: %q", tool, message)
		}
	}
	equal(t, "her note", c.call("read", `{"id":"`+id+`"}`, hers...)["content"], any("hers"))
}

func TestMCPHidesAnUnexpectedError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	c := newClientAt(t, built, Hosted, path)
	_, claude := c.makeToken("claude", c.signUp("alice"))
	// The token still works, but the notes cannot be read.
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.Exec(`ALTER TABLE notes RENAME TO gone`); err != nil {
		t.Fatal(err)
	}
	equal(t, "message", c.callFails("search", `{}`, claude...), "Something went wrong.")
}
