package server

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/db"
)

const (
	issuer   = "https://" + loginHost
	verifier = "a-verifier-of-the-tests-that-is-long-enough-1234"
)

func challengeOf(verifier string) string {
	hash := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// with returns the values with some changed: pairs of a name and a value, where
// "-" takes the name away.
func with(values url.Values, changes ...string) url.Values {
	for i := 0; i < len(changes); i += 2 {
		if changes[i+1] == "-" {
			values.Del(changes[i])
		} else {
			values.Set(changes[i], changes[i+1])
		}
	}
	return values
}

// asking is the page that ChatGPT sends the person to.
func asking(changes ...string) string {
	return authorizePath + "?" + with(url.Values{
		"response_type": {"code"}, "client_id": {appID}, "redirect_uri": {appRedirect}, "scope": {"mcp"},
		"state": {"a state&+="}, "resource": {issuer + "/mcp"}, "code_challenge": {challengeOf(verifier)}, "code_challenge_method": {"S256"},
	}, changes...).Encode()
}

// press posts the form of the page as the user that it shows.
func (c *client) press(page, answer, userID string, headers ...string) response {
	c.t.Helper()
	return c.post(page, url.Values{"answer": {answer}, "user": {userID}}, headers...)
}

// sentBack checks that the person goes back to ChatGPT and returns with what.
func (c *client) sentBack(res response) url.Values {
	c.t.Helper()
	c.is(res, 303)
	to, err := url.Parse(res.header.Get("Location"))
	if err != nil {
		c.t.Fatal(err)
	}
	q := to.Query()
	to.RawQuery = ""
	equal(c.t, "sent to", to.String(), appRedirect)
	equal(c.t, "iss", q.Get("iss"), issuer)
	return q
}

// allow connects as the user, up to the code.
func (c *client) allow(username string, session []string) string {
	c.t.Helper()
	code := c.sentBack(c.press(asking(), "allow", c.userID(username).String(), session...)).Get("code")
	if code == "" {
		c.t.Fatal("no code")
	}
	return code
}

// exchange asks for a token as ChatGPT does.
func (c *client) exchange(code string, changes ...string) response {
	c.t.Helper()
	return c.post(tokenPath, with(url.Values{
		"grant_type": {"authorization_code"}, "client_id": {appID}, "redirect_uri": {appRedirect},
		"code": {code}, "code_verifier": {verifier}, "resource": {issuer + "/mcp"},
	}, changes...))
}

// connect returns the headers of ChatGPT connected to the account.
func (c *client) connect(username string, session []string) []string {
	c.t.Helper()
	token := c.is(c.exchange(c.allow(username, session)), 200)["access_token"].(string)
	return []string{"Authorization", "Bearer " + token}
}

func TestOAuthFromTheFirstRequestToTheNotes(t *testing.T) {
	c := accountsClient(t, Hosted)
	res := c.postMCP(`{}`)
	c.is(res, 401)
	equal(t, "challenge", res.header.Get("WWW-Authenticate"),
		`Bearer realm="witt", resource_metadata="`+issuer+`/.well-known/oauth-protected-resource/mcp", scope="mcp"`)
	equal(t, "resource", text(t, c.is(c.send("GET", "/.well-known/oauth-protected-resource/mcp", ""), 200)),
		`{"authorization_servers":["`+issuer+`"],"resource":"`+issuer+`/mcp","scopes_supported":["mcp"]}`)
	equal(t, "server", text(t, c.is(c.send("GET", "/.well-known/oauth-authorization-server", ""), 200)),
		`{"authorization_endpoint":"`+issuer+`/oauth/authorize","authorization_response_iss_parameter_supported":true,`+
			`"client_id_metadata_document_supported":true,"code_challenge_methods_supported":["S256"],`+
			`"grant_types_supported":["authorization_code"],"issuer":"`+issuer+`","response_types_supported":["code"],`+
			`"scopes_supported":["mcp"],"token_endpoint":"`+issuer+`/oauth/token","token_endpoint_auth_methods_supported":["none"]}`)

	alice := c.signUp("alice")
	page := c.send("GET", asking(), "", alice...)
	c.is(page, 200)
	if csp := page.header.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' https://chatgpt.com;") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("policy = %s", csp)
	}
	if !strings.Contains(page.body, "<strong>alice</strong>") || !strings.Contains(page.body, "90 days") {
		t.Errorf("the page does not say whose notes, or for how long: %s", page.body)
	}
	// The form is posted as it is on the page.
	action := html.UnescapeString(regexp.MustCompile(`action="([^"]*)"`).FindStringSubmatch(page.body)[1])
	userID := regexp.MustCompile(`name="user" value="([^"]*)"`).FindStringSubmatch(page.body)[1]
	back := c.sentBack(c.press(action, "allow", userID, alice...))
	equal(t, "state", back.Get("state"), "a state&+=")

	res = c.exchange(back.Get("code"))
	granted := c.is(res, 200)
	equal(t, "cache", res.header.Get("Cache-Control"), "no-store")
	token := granted["access_token"].(string)
	delete(granted, "access_token")
	equal(t, "granted", text(t, granted), `{"expires_in":7776000,"scope":"mcp","token_type":"Bearer"}`)

	chatgpt := []string{"Authorization", "Bearer " + token}
	id := c.call("create", `{"content":"From ChatGPT"}`, chatgpt...)["id"].(string)
	equal(t, "author", c.authors(c.userID("alice"), id)[0].ID, "chatgpt")
	c.is(c.send("GET", "/api/notes/"+id, "", alice...), 200)

	// The token opens the MCP server alone.
	for _, path := range []string{"/api/notes", "/api/user", "/api/tokens", "/api/events"} {
		c.is(c.send("GET", path, "", chatgpt...), 401)
	}

	_, tokens := c.tokens(alice)
	equal(t, "tokens", len(tokens), 1)
	created, _ := time.Parse(time.RFC3339, tokens[0]["createdAt"].(string))
	expires, _ := time.Parse(time.RFC3339, tokens[0]["expiresAt"].(string))
	equal(t, "access", expires.Sub(created), db.ConnectionAge)
	// One more connection leaves this one as it is.
	c.connect("alice", alice)
	c.call("read", `{"id":"`+id+`"}`, chatgpt...)
	c.is(c.send("DELETE", "/api/tokens/"+tokens[0]["id"].(string), "", alice...), 204)
	res = c.postMCP(`{}`, chatgpt...)
	c.is(res, 401)
	if !strings.Contains(res.header.Get("WWW-Authenticate"), "resource_metadata=") {
		t.Error("a revoked token does not say how to connect again")
	}
}

func TestOAuthAfterSigningIn(t *testing.T) {
	c := accountsClient(t, Hosted)
	c.signUp("alice")
	page := asking()
	query := strings.TrimPrefix(page, authorizePath)
	res := c.send("GET", page, "")
	c.is(res, 303)
	equal(t, "sent to", res.header.Get("Location"), "/login"+query)

	// The pages keep the query for each other, also after a wrong password, and say what the person came for.
	for _, res := range []response{c.send("GET", "/login"+query, ""), c.form("/login"+query, "alice", "wrong"), c.send("GET", "/signup"+query, ""), c.form("/signup"+query, "bob", "short")} {
		for _, want := range []string{"/login" + query, "/signup" + query, "To connect ChatGPT"} {
			if !strings.Contains(html.UnescapeString(res.body), want) {
				t.Errorf("no %s in the page: %s", want, res.body)
			}
		}
	}
	for _, path := range []string{"/login", "/login?client_id=another"} {
		if strings.Contains(c.send("GET", path, "").body, "ChatGPT") {
			t.Errorf("%s speaks of ChatGPT to a person who did not come from it", path)
		}
	}
	res = c.form("/signup"+query, "bob", loginPassword)
	c.is(res, 303)
	equal(t, "after making an account", res.header.Get("Location"), page)
	res = c.form("/login"+query, "alice", loginPassword)
	c.is(res, 303)
	equal(t, "after signing in", res.header.Get("Location"), page)
	equal(t, "signed in already", c.send("GET", "/login"+query, "", c.signIn("alice")...).header.Get("Location"), page)
	equal(t, "without an app", c.form("/login?next=https://example.com", "alice", loginPassword).header.Get("Location"), "/")
}

func TestOAuthRefusesAnotherApp(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	for _, page := range []string{
		authorizePath,
		asking() + "&a;b", asking("client_id", "-"), asking("client_id", "https://example.com/client.json"), asking("client_id", appID+"/"),
		asking("redirect_uri", "-"), asking("redirect_uri", "https://example.com/"), asking("redirect_uri", appRedirect+"/x"), asking("redirect_uri", "http://127.0.0.1/callback"),
	} {
		for _, res := range []response{c.send("GET", page, ""), c.send("GET", page, "", alice...), c.press(page, "allow", c.userID("alice").String(), alice...)} {
			c.is(res, 400)
			if to := res.header.Get("Location"); to != "" {
				t.Errorf("%s: sent to %s", page, to)
			}
		}
	}
}

func TestOAuthTellsTheAppWhatIsWrong(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice := c.signUp("alice")
	id := c.userID("alice").String()
	for _, test := range []struct{ name, value, want string }{
		{"response_type", "token", "unsupported_response_type"},
		{"response_type", "-", "unsupported_response_type"},
		{"code_challenge", "-", "invalid_request"},
		{"code_challenge", "short", "invalid_request"},
		{"code_challenge_method", "plain", "invalid_request"},
		{"code_challenge_method", "-", "invalid_request"},
		{"resource", "-", "invalid_target"},
		{"resource", issuer, "invalid_target"},
		{"resource", "https://example.com/mcp", "invalid_target"},
	} {
		page := asking(test.name, test.value)
		for _, res := range []response{c.send("GET", page, "", alice...), c.press(page, "allow", id, alice...)} {
			back := c.sentBack(res)
			equal(t, test.name+"="+test.value, back.Get("error"), test.want)
			equal(t, "state", back.Get("state"), "a state&+=")
			equal(t, "code", back.Get("code"), "")
		}
	}
	back := c.sentBack(c.press(asking("state", "-"), "cancel", id, alice...))
	equal(t, "cancel", back.Get("error"), "access_denied")
	equal(t, "state that was not sent", back.Has("state"), false)
}

func TestOAuthAsksThePersonWhoIsSignedIn(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	aliceID := c.userID("alice").String()

	// The page was opened by alice, and then bob signed in.
	res := c.press(asking(), "allow", aliceID, bob...)
	c.is(res, 409)
	if !strings.Contains(res.body, "<strong>bob</strong>") || !strings.Contains(res.body, `role="alert"`) {
		t.Errorf("the page does not say that the account is another: %s", res.body)
	}
	// Or signed out.
	res = c.press(asking(), "allow", aliceID)
	c.is(res, 303)
	equal(t, "signed out", strings.HasPrefix(res.header.Get("Location"), "/login?"), true)
	// Another site cannot press Allow.
	c.is(c.press(asking(), "allow", aliceID, append([]string{"Origin", "https://example.com", "Sec-Fetch-Site", "cross-site"}, alice...)...), 403)
	if _, tokens := c.tokens(alice); len(tokens) != 0 {
		t.Errorf("tokens = %v, want none", tokens)
	}
}

func TestOAuthCodeIsForOneTokenOfTheApp(t *testing.T) {
	c := accountsClient(t, Hosted)
	alice, bob := c.signUp("alice"), c.signUp("bob")
	code := c.allow("alice", alice)
	for _, test := range []struct {
		name, value, want string
		status            int
	}{
		{"client_id", "-", "invalid_client", 401},
		{"client_id", "https://example.com/client.json", "invalid_client", 401},
		{"grant_type", "refresh_token", "unsupported_grant_type", 400},
		{"redirect_uri", "https://example.com/", "invalid_grant", 400},
		{"resource", "https://example.com/mcp", "invalid_target", 400},
		{"code", "-", "invalid_grant", 400},
		{"code", "another", "invalid_grant", 400},
		{"code_verifier", "-", "invalid_grant", 400},
		{"code_verifier", challengeOf(verifier), "invalid_grant", 400},
	} {
		equal(t, test.name+"="+test.value, c.refused(c.exchange(code, test.name, test.value), test.status), test.want)
	}

	// The code of another person changes nothing. Of many who send this one, one has a token.
	bobs := c.allow("bob", bob)
	var wait sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wait.Go(func() { statuses[i] = c.exchange(code).status })
	}
	wait.Wait()
	granted := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			granted++
		}
	}
	equal(t, "tokens for a code", granted, 1)
	_, tokens := c.tokens(alice)
	equal(t, "tokens", len(tokens), 1)
	c.is(c.exchange(bobs, "redirect_uri", "-", "resource", "-"), 200)

	// The last code is the one that works.
	first, second := c.allow("alice", alice), c.allow("alice", alice)
	c.refused(c.exchange(first), 400)
	c.is(c.exchange(second), 200)
}

func TestOAuthCodeExpires(t *testing.T) {
	o := newOAuth(nil, strings.ToUpper(loginHost))
	equal(t, "issuer", o.issuer, issuer)
	now := time.Now()
	one, two := uuid.New(), uuid.New()
	code := o.newCode(one, challengeOf(verifier), now)
	if _, ok := o.useCode(code, verifier, now.Add(codeAge)); ok {
		t.Error("the code works after its time")
	}
	equal(t, "codes kept", len(o.codes), 0)
	code = o.newCode(two, challengeOf("short"), now)
	if _, ok := o.useCode(code, "short", now); ok {
		t.Error("a verifier that can be guessed works")
	}
	code = o.newCode(two, challengeOf(verifier), now)
	got, ok := o.useCode(code, verifier, now.Add(codeAge-time.Second))
	if !ok || got != two {
		t.Errorf("user = %v, %v, want %v", got, ok, two)
	}
}

func TestLocalServerHasNoOAuth(t *testing.T) {
	c := accountsClient(t, Local)
	for _, path := range []string{resourceMetadataPath, serverMetadataPath, "/.well-known/openid-configuration"} {
		c.is(c.send("GET", path, ""), 404)
	}
	res := c.postMCP(`{}`)
	c.is(res, 401)
	equal(t, "challenge", res.header.Get("WWW-Authenticate"), bearerChallenge)
	c.is(c.exchange("code"), 405)
}
