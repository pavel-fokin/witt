package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/pavel-fokin/witt/internal/core"
)

// makeToken makes a token as the person of the session, and returns its id and
// the headers of a request with it.
func (c *client) makeToken(name string, session []string) (id string, bearer []string) {
	c.t.Helper()
	made := c.is(c.send("POST", "/api/tokens", fmt.Sprintf(`{"name":%q}`, name), session...), 201)
	token := made["token"].(string)
	equal(c.t, "hint", made["hint"], any(token[len(token)-4:]))
	equal(c.t, "prefix", strings.HasPrefix(token, "witt_"), true)
	return made["id"].(string), []string{"Authorization", "Bearer " + token}
}

// tokens returns the answer of the list, and its tokens.
func (c *client) tokens(session []string) (answer map[string]any, tokens []map[string]any) {
	c.t.Helper()
	answer = c.is(c.send("GET", "/api/tokens", "", session...), 200)
	for _, token := range answer["tokens"].([]any) {
		tokens = append(tokens, token.(map[string]any))
	}
	return answer, tokens
}

func TestTokenOfAPersonFromMakingToRevoking(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	if _, tokens := c.tokens(alice); len(tokens) != 0 {
		t.Fatalf("tokens = %v, want none", tokens)
	}
	id, claude := c.makeToken("claude", alice)
	_, tokens := c.tokens(alice)
	equal(t, "name", tokens[0]["name"], any("claude"))
	if _, used := tokens[0]["usedAt"]; used {
		t.Error("a token that nobody used has a time of use")
	}
	if list := c.send("GET", "/api/tokens", "", alice...).body; strings.Contains(list, claude[1][len("Bearer "):]) {
		t.Errorf("the list has the token: %s", list)
	}

	// It opens the notes of the person, and its name is the author.
	note := c.is(c.send("POST", "/api/notes", `{"content":"one"}`, claude...), 201)["id"].(string)
	c.is(c.send("PUT", "/api/notes/"+note, `{"content":"two","revision":1}`, alice...), 200)
	c.is(c.send("GET", "/api/notes/"+note, "", claude...), 200)
	revisions := c.list(c.send("GET", "/api/notes/"+note+"/revisions", "", alice...), 200)
	equal(t, "author of the edit", fmt.Sprint(revisions[0]["actor"]), "map[type:user]")
	equal(t, "author of the note", fmt.Sprint(revisions[1]["actor"]), "map[id:claude type:agent]")
	sameReads(t, "reads", c.counts(note, alice...), "agent claude 1")
	_, tokens = c.tokens(alice)
	equal(t, "used", tokens[0]["usedAt"] != nil, true)

	// Another of the same name works beside it, and stays when it is revoked.
	_, second := c.makeToken("claude", alice)
	c.is(c.send("DELETE", "/api/tokens/"+id, "", alice...), 204)
	c.refused(c.send("GET", "/api/notes", "", claude...), 401)
	equal(t, "notes by the other", len(c.list(c.send("GET", "/api/notes", "", second...), 200)), 1)
	c.refused(c.send("DELETE", "/api/tokens/"+id, "", alice...), 404)
	revisions = c.list(c.send("GET", "/api/notes/"+note+"/revisions", "", alice...), 200)
	equal(t, "author after that", fmt.Sprint(revisions[1]["actor"]), "map[id:claude type:agent]")
}

func TestTokensAreOfOnePerson(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	id, token := c.makeToken("claude", alice)
	c.is(c.send("POST", "/api/notes", `{"content":"bob's"}`, bob...), 201)

	equal(t, "bob's notes by alice's token", len(c.list(c.send("GET", "/api/notes", "", token...), 200)), 0)
	if _, tokens := c.tokens(bob); len(tokens) != 0 {
		t.Errorf("bob sees %v", tokens)
	}
	c.refused(c.send("DELETE", "/api/tokens/"+id, "", bob...), 404)
	c.refused(c.send("DELETE", "/api/tokens/nonsense", "", bob...), 404)
	c.is(c.send("GET", "/api/user", "", token...), 200)
}

func TestOnlyAPersonManagesTokens(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	id, token := c.makeToken("claude", alice)
	for _, headers := range [][]string{token, append(token, alice...), c.token()} {
		c.refused(c.send("GET", "/api/tokens", "", headers...), 404)
		c.refused(c.send("POST", "/api/tokens", `{"name":"more"}`, headers...), 404)
		c.refused(c.send("DELETE", "/api/tokens/"+id, "", headers...), 404)
	}
	c.refused(c.send("GET", "/api/tokens", ""), 401)
	c.refused(c.send("POST", "/api/tokens", `{"name":"more"}`), 401)

	// The desktop app has no sign-in, and the tokens are those of the server.
	desktop := newClient(t, built)
	desktop.refused(desktop.send("GET", "/api/tokens", ""), 404)
}

func TestTokenOfTheServerIsListedApart(t *testing.T) {
	c := accountsClient(t, Local)
	person := c.signUp("pavel", "RemoteAddr", "127.0.0.1:5000") // takes the installation's user
	equal(t, "user", userOf(t, c.app).Username, "pavel")
	answer, _ := c.tokens(person)
	equal(t, "without it", answer["server"], any(false))
	c.token()
	answer, tokens := c.tokens(person)
	equal(t, "with it", answer["server"], any(true))
	equal(t, "tokens", len(tokens), 0)
}

func TestTokenNeedsAName(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	for _, name := range []string{"", "Claude", "my claude", "клод", strings.Repeat("a", 65)} {
		message := c.refused(c.send("POST", "/api/tokens", fmt.Sprintf(`{"name":%q}`, name), alice...), 400)
		if !strings.Contains(message, "lowercase") {
			t.Errorf("%q: %s", name, message)
		}
	}
	if _, tokens := c.tokens(alice); len(tokens) != 0 {
		t.Errorf("tokens = %v, want none", tokens)
	}
	if !(core.Actor{Type: core.ActorAgent, ID: strings.Repeat("a", 64)}).Valid() {
		t.Error("the longest name cannot be an author")
	}
}

func TestTokenForTheSyncOfAnAccount(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	c.is(c.send("POST", "/api/notes", `{"content":"of alice"}`, alice...), 201)
	made := c.is(c.send("POST", "/api/tokens", `{"name":"mac","sync":true}`, alice...), 201)
	bearer := []string{"Authorization", "Bearer " + made["token"].(string)}

	page := c.is(c.send("GET", "/api/events", "", bearer...), 200)
	equal(t, "account", page["userId"], any(c.userID("alice").String()))
	equal(t, "events", len(page["events"].([]any)), 1)
	c.refused(c.send("GET", "/api/notes", "", bearer...), 401)
	_, tokens := c.tokens(alice)
	equal(t, "tokens", len(tokens), 1)
	equal(t, "for sync", tokens[0]["sync"], any(true))
	c.is(c.send("DELETE", "/api/tokens/"+made["id"].(string), "", alice...), 204)
	c.refused(c.send("GET", "/api/events", "", bearer...), 401)

	// A local server has nothing to sync with.
	local := accountsClient(t, Local)
	local.refused(local.send("POST", "/api/tokens", `{"name":"mac","sync":true}`, local.signUp("bob")...), 400)
}
