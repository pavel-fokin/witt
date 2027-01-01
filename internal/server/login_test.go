package server

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const (
	loginHost     = "witt-production.up.railway.app"
	loginPassword = "example password +&"
	testToken     = "0123456789abcdef0123456789abcdef-token"
)

var formType = []string{"Content-Type", "application/x-www-form-urlencoded"}

// accountsClient serves a mode with sign-in on a new database.
func accountsClient(t *testing.T, mode Mode) *client {
	t.Helper()
	return newClientAt(t, built, mode, filepath.Join(t.TempDir(), "test.db"))
}

// form posts a username and a password to a page.
func (c *client) form(path, username, password string, headers ...string) response {
	c.t.Helper()
	return c.post(path, url.Values{"username": {username}, "password": {password}}, headers...)
}

// post sends the values of a form.
func (c *client) post(path string, values url.Values, headers ...string) response {
	c.t.Helper()
	return c.send("POST", path, values.Encode(), append(formType, headers...)...)
}

// cookieOf returns the session cookie that a response sets.
func cookieOf(t *testing.T, res response) *http.Cookie {
	t.Helper()
	cookie, err := http.ParseSetCookie(res.header.Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err, res.header)
	}
	return cookie
}

// signUp makes an account and returns the headers of its session.
func (c *client) signUp(username string, headers ...string) []string {
	c.t.Helper()
	return c.session(c.form("/signup", username, loginPassword, headers...), headers)
}

// session returns the headers of the session that a sign-in or sign-up starts.
func (c *client) session(res response, headers []string) []string {
	c.t.Helper()
	c.is(res, 303)
	cookie := cookieOf(c.t, res)
	return append([]string{"Cookie", cookie.Name + "=" + cookie.Value}, headers...)
}

// signIn returns the headers of a session of an account.
func (c *client) signIn(username string, headers ...string) []string {
	c.t.Helper()
	return c.session(c.form("/login", username, loginPassword, headers...), headers)
}

// token gives the API token to the installation's user.
func (c *client) token() []string {
	c.t.Helper()
	if err := c.db.ReplaceTokens(c.t.Context(), userOf(c.t, c.app).ID, db.ScopeAPI, db.HashToken(testToken), time.Now()); err != nil {
		c.t.Fatal(err)
	}
	return []string{"Authorization", "Bearer " + testToken}
}

func TestSignUpSignInAndOut(t *testing.T) {
	for name, mode := range map[string]Mode{"local": Local, "hosted": Hosted} {
		t.Run(name, func(t *testing.T) {
			c := accountsClient(t, mode)
			session := c.signUp("Alice")
			equal(t, "username", c.is(c.send("GET", "/api/user", "", session...), 200)["username"], any("alice"))
			equal(t, "notes", len(c.list(c.send("GET", "/api/notes", "", session...), 200)), 0)
			c.is(c.send("GET", "/", "", session...), 200)

			// A signed-in person is sent to the notes.
			for _, path := range []string{"/login", "/signup"} {
				res := c.send("GET", path, "", session...)
				c.is(res, 303)
				equal(t, path+" redirect", res.header.Get("Location"), "/")
			}

			c.send("POST", "/logout", "", session...)
			res := c.send("POST", "/logout", "", session...)
			c.is(res, 303)
			equal(t, "logout redirect", res.header.Get("Location"), "/login")
			equal(t, "cookie cleared", cookieOf(t, res).MaxAge, -1)
			c.refused(c.send("GET", "/api/notes", "", session...), 401)

			// The same password signs in again, in any case of the username.
			again := c.signIn("ALICE")
			c.is(c.send("GET", "/api/notes", "", again...), 200)
		})
	}
}

func TestSignInRefusesWithoutSayingWhy(t *testing.T) {
	c := accountsClient(t, Local)
	c.signUp("alice")
	for _, who := range [][2]string{{"alice", "wrong password, long enough"}, {"nobody", loginPassword}, {"", ""}} {
		res := c.form("/login", who[0], who[1])
		c.is(res, 401)
		if !strings.Contains(res.body, "Username or password is incorrect.") || res.header.Get("Set-Cookie") != "" {
			t.Errorf("%v: %s", who, res.body)
		}
	}
}

func TestSignUpRefuses(t *testing.T) {
	c := accountsClient(t, Local)
	c.signUp("alice")
	for _, test := range []struct {
		username, password, message string
		status                      int
	}{
		{"alice", loginPassword, "That username is taken.", 409},
		{"ALICE", loginPassword, "That username is taken.", 409},
		{"api", loginPassword, "That username is taken.", 409},
		{"bob", "short", "at least 15 characters", 400},
		{"bo.b", loginPassword, "A username has", 400},
		{"-bob", loginPassword, "A username has", 400},
	} {
		res := c.form("/signup", test.username, test.password)
		c.is(res, test.status)
		if !strings.Contains(res.body, test.message) || res.header.Get("Set-Cookie") != "" {
			t.Errorf("%s: %s", test.username, res.body)
		}
	}
	// The form fields are for a new password, and each page links to the other.
	res := c.send("GET", "/signup", "")
	for _, want := range []string{`autocomplete="new-password"`, `href="/login"`, `name="username"`, "Up to 39 letters", "At least 15 characters."} {
		if !strings.Contains(res.body, want) {
			t.Errorf("sign-up page lacks %s", want)
		}
	}
	if !strings.Contains(c.send("GET", "/login", "").body, `href="/signup"`) {
		t.Error("sign-in page does not link to sign-up")
	}
}

func TestNotSignedIn(t *testing.T) {
	for _, mode := range []Mode{Local, Hosted} {
		c := accountsClient(t, mode)
		res := c.send("GET", "/notes/abc234", "")
		c.is(res, 303)
		equal(t, "redirect", res.header.Get("Location"), "/login")
		c.refused(c.send("GET", "/api/notes", ""), 401)
		c.refused(c.send("POST", "/api/notes", `{"content":"blocked"}`), 401)
		c.refused(c.send("GET", "/api/notes", "", "Cookie", localCookie+"="+"nonsense", "Cookie", hostedCookie+"=nonsense"), 401)
		c.is(c.send("GET", "/login", ""), 200)
		// The public files stay public.
		c.is(c.send("GET", "/manifest.webmanifest", ""), 200)
		c.is(c.send("GET", "/apple-touch-icon.png", ""), 200)
		if csp := c.send("GET", "/login", "").header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self'") {
			t.Errorf("the policy blocks the icon: %s", csp)
		}
	}
}

func TestExpiredSession(t *testing.T) {
	c := accountsClient(t, Local)
	now := time.Now()
	if err := c.db.CreateSession(t.Context(), db.HashToken("expired"), userOf(c.t, c.app).ID, now.Add(-sessionAge), now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", "Cookie", localCookie+"=expired"), 401)
}

func TestSessionCookieAttributes(t *testing.T) {
	for _, test := range []struct {
		mode   Mode
		name   string
		secure bool
	}{{Local, "witt_session", false}, {Hosted, "__Host-witt_session", true}} {
		c := accountsClient(t, test.mode)
		c.signUp("alice")
		res := c.form("/login", "alice", loginPassword)
		cookie := cookieOf(t, res)
		equal(t, "name", cookie.Name, test.name)
		equal(t, "secure", cookie.Secure, test.secure)
		equal(t, "http only", cookie.HttpOnly, true)
		equal(t, "same site", cookie.SameSite, http.SameSiteLaxMode)
		equal(t, "path", cookie.Path, "/")
		equal(t, "domain", cookie.Domain, "")
		equal(t, "lifetime", cookie.MaxAge, int(sessionAge.Seconds()))
		equal(t, "redirect", res.header.Get("Location"), "/")
	}
}

func TestHostedHostsAndHeaders(t *testing.T) {
	c := accountsClient(t, Hosted)
	c.refused(c.send("GET", "/", "", "Host", "localhost"), 403)
	c.refused(c.send("GET", "/login", "", "Host", "other.up.railway.app"), 403)
	c.refused(c.send("GET", "/", "", "Host", "other.up.railway.app", "X-Forwarded-Host", loginHost), 403)
	res := c.send("GET", "/login", "")
	equal(t, "cache control", res.header.Get("Cache-Control"), "no-store")
	equal(t, "hsts", res.header.Get("Strict-Transport-Security") != "", true)
	equal(t, "content type", res.header.Get("Content-Type"), "text/html; charset=utf-8")
	session := c.signUp("alice")
	equal(t, "api cache control", c.send("GET", "/api/notes", "", session...).header.Get("Cache-Control"), "no-store")

	// Another site cannot post for a person, nor sign them out.
	c.refused(c.form("/login", "alice", loginPassword, "Origin", "https://elsewhere.example"), 403)
	c.refused(c.send("POST", "/logout", "", append(session, "Origin", "https://elsewhere.example")...), 403)
	c.refused(c.send("POST", "/api/notes", `{"content":"x"}`, append(session, "Origin", "https://elsewhere.example")...), 403)
	c.is(c.send("POST", "/api/notes", `{"content":"x"}`, append(session, "Origin", "https://"+loginHost)...), 201)
}

func TestLocalHostsAndHeaders(t *testing.T) {
	c := accountsClient(t, Local)
	c.refused(c.send("GET", "/login", "", "Host", loginHost), 403)
	c.is(c.send("GET", "/login", "", "Host", "127.0.0.1:8080"), 200)
	res := c.send("GET", "/login", "")
	equal(t, "hsts", res.header.Get("Strict-Transport-Security"), "")
}

func TestServerConfig(t *testing.T) {
	c := accountsClient(t, Local)
	for _, host := range []string{"", "https://" + loginHost, "127.0.0.1", loginHost + ":443", "localhost"} {
		if _, err := New(c.app, built, Config{Mode: Hosted, Host: host, Store: c.db}); err == nil {
			t.Errorf("host %q unexpectedly accepted", host)
		}
	}
	if _, err := New(c.app, built, Config{Mode: Local}); err == nil {
		t.Error("sign-in accepted without a store")
	}
	if _, err := New(c.app, built, Config{Mode: Desktop}); err != nil {
		t.Error(err)
	}
}

func TestDesktopNeedsNoSignIn(t *testing.T) {
	c := newClient(t, built)
	c.is(c.send("GET", "/", ""), 200)
	equal(t, "username", c.is(c.send("GET", "/api/user", ""), 200)["username"], any("local"))
	c.is(c.send("POST", "/api/notes", `{"content":"x"}`), 201)
	c.refused(c.send("GET", "/api/notes/abc234", ""), 404)
}

func TestClaimFromThisComputer(t *testing.T) {
	c := accountsClient(t, Local)
	note, err := c.app.Create(t.Context(), "made by the CLI", "")
	if err != nil {
		t.Fatal(err)
	}
	session := c.signUp("Pavel", "RemoteAddr", "127.0.0.1:5000")
	notes := c.list(c.send("GET", "/api/notes", "", session...), 200)
	equal(t, "notes", len(notes), 1)
	equal(t, "note", notes[0]["id"], any(note.ShortID))
	equal(t, "username", c.is(c.send("GET", "/api/user", "", session...), 200)["username"], any("pavel"))

	// The CLI acts as the same user, now with a name.
	user, err := c.db.Installation(t.Context())
	if err != nil || user.Username != "pavel" || user.ID != note.UserID {
		t.Errorf("installation user = %+v, %v", user, err)
	}

	// Once claimed, another sign-up from here makes a new account.
	other := c.signUp("second", "RemoteAddr", "[::1]:5000")
	equal(t, "second's notes", len(c.list(c.send("GET", "/api/notes", "", other...), 200)), 0)
}

// The first sync gives the installation's user the id of the server's account. A
// request that waits for it to end is still the person's.
func TestRequestDuringTheFirstSync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	c := newClientAt(t, built, Local, path)
	session := c.signUp("pavel", "RemoteAddr", "127.0.0.1:5000")
	note, err := c.app.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	syncing, err := db.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer syncing.Close()

	answer := make(chan response, 1)
	account := uuid.New()
	err = syncing.InTx(t.Context(), func(s core.Store) error {
		if err := s.Join(t.Context(), account); err != nil {
			return err
		}
		go func() { answer <- c.send("DELETE", "/api/notes/"+note.ShortID, "", session...) }()
		select {
		case res := <-answer:
			t.Errorf("answered %d before the end of the sync", res.status)
			answer <- res
		case <-time.After(200 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := <-answer; res.status >= 300 {
		t.Errorf("answer = %d %s, want the note deleted", res.status, res.body)
	}
	equal(t, "notes left", len(c.list(c.send("GET", "/api/notes", "", session...), 200)), 0)
}

func TestClaimNeedsThisComputer(t *testing.T) {
	c := accountsClient(t, Local)
	if _, err := c.app.Create(t.Context(), "made by the CLI", ""); err != nil {
		t.Fatal(err)
	}
	session := c.signUp("visitor") // the address of a request in tests is not loopback
	equal(t, "notes of a visitor", len(c.list(c.send("GET", "/api/notes", "", session...), 200)), 0)
	user, err := c.db.Installation(t.Context())
	if err != nil || user.PasswordHash != "" || user.Username != "local" {
		t.Errorf("installation user = %+v, %v", user, err)
	}
}

// Behind a proxy on the same computer, everyone seems to be there.
func TestHostedNeverClaims(t *testing.T) {
	c := accountsClient(t, Hosted)
	if _, err := c.app.Create(t.Context(), "made by the CLI", ""); err != nil {
		t.Fatal(err)
	}
	session := c.signUp("visitor", "RemoteAddr", "127.0.0.1:5000")
	equal(t, "notes of a visitor", len(c.list(c.send("GET", "/api/notes", "", session...), 200)), 0)
	user, err := c.db.Installation(t.Context())
	if err != nil || user.PasswordHash != "" {
		t.Errorf("installation user = %+v, %v", user, err)
	}
}

func TestLanding(t *testing.T) {
	equal(t, "local", accountsClient(t, Local).send("GET", "/", "").header.Get("Location"), "/login")
	c := accountsClient(t, Hosted)
	res := c.send("GET", "/", "")
	c.is(res, 200)
	for _, want := range []string{`href="/login"`, `href="/signup"`, "https://" + loginHost + "/mcp", "Save this to witt with the tag #idea."} {
		if !strings.Contains(res.body, want) {
			t.Errorf("the landing page lacks %s", want)
		}
	}
	// It is at the one address, and only for a person without a session.
	equal(t, "a note", c.send("GET", "/notes/abc234", "").header.Get("Location"), "/login")
	notes := c.send("GET", "/", "", c.signUp("alice")...)
	c.is(notes, 200)
	if notes.body == res.body {
		t.Error("a signed-in person gets the landing page")
	}
}

func TestTokenActsAsItsUser(t *testing.T) {
	c := accountsClient(t, Hosted)
	token := c.token()
	bearer := func(header string) []string { return []string{"Authorization", header} }

	// The token is for the installation's user, who has no sign-in here.
	id := c.is(c.send("POST", "/api/notes", `{"content":"from a program"}`, token...), 201)["id"].(string)
	equal(t, "user", c.is(c.send("GET", "/api/user", "", token...), 200)["username"], any("local"))
	equal(t, "sign-out flag", c.is(c.send("GET", "/api/user", "", token...), 200)["signOut"], any(false))
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"changed","revision":1}`, bearer("bearer "+testToken)...), 200)
	revisions := c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", token...), 200)
	equal(t, "source", revisions[0]["source"], any("api"))
	equal(t, "cache control", c.send("GET", "/api/notes", "", token...).header.Get("Cache-Control"), "no-store")

	// Other accounts' notes are out of its reach.
	other := c.signUp("alice")
	c.refused(c.send("GET", "/api/notes/"+id, "", other...), 404)

	for _, header := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "Bearer " + testToken + "x", "Basic " + testToken, testToken} {
		res := c.send("GET", "/api/notes/"+id, "", bearer(header)...)
		c.refused(res, 401)
		equal(t, "challenge", res.header.Get("WWW-Authenticate"), `Bearer realm="witt"`)
		if strings.Contains(res.body, testToken) {
			t.Errorf("token in the answer to %q", header)
		}
	}
	c.refused(c.send("POST", "/api/notes", `{"content":"blocked"}`, bearer("Bearer wrong")...), 401)
	// A request with the header is judged by it alone.
	c.refused(c.send("GET", "/api/notes", "", append(other, "Authorization", "Bearer wrong")...), 401)
	c.refused(c.send("GET", "/api/notes", "", "Host", "localhost", "Authorization", "Bearer "+testToken), 403)
	// The token does not open the page.
	c.is(c.send("GET", "/notes/abc234", "", token...), 303)

	// Without a token in the database, the header finds no one.
	if err := c.db.DeleteTokens(t.Context(), userOf(c.t, c.app).ID, db.ScopeAPI); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", token...), 401)
}

func TestSignInLimitsAttempts(t *testing.T) {
	c := accountsClient(t, Local)
	c.signUp("alice")
	c.signUp("bob")
	for range attemptLimit {
		c.is(c.form("/login", "alice", "incorrect"), 401)
	}
	res := c.form("/login", "Alice", loginPassword)
	c.is(res, 429)
	equal(t, "retry after", res.header.Get("Retry-After"), "60")
	equal(t, "cookie", res.header.Get("Set-Cookie"), "")
	// Another username is not refused.
	c.is(c.form("/login", "bob", loginPassword), 303)
}

func TestCorrectSignInResetsFailures(t *testing.T) {
	c := accountsClient(t, Local)
	c.signUp("alice")
	for range attemptLimit - 1 {
		c.is(c.form("/login", "alice", "incorrect"), 401)
	}
	c.is(c.form("/login", "alice", loginPassword), 303)
	for range attemptLimit {
		c.is(c.form("/login", "alice", "incorrect"), 401)
	}
	c.is(c.form("/login", "alice", loginPassword), 429)
}

// Behind a proxy the address of the connection, and what the headers say of the
// client, can differ in each request.
func TestHostedLimitsAttemptsFromAnyAddress(t *testing.T) {
	c := accountsClient(t, Hosted)
	c.signUp("alice")
	from := func(i int) []string {
		address := fmt.Sprintf("203.0.113.%d", i)
		return []string{"RemoteAddr", address + ":1000", "X-Forwarded-For", address, "X-Real-IP", address}
	}
	for i := range attemptLimit {
		c.is(c.form("/login", "alice", "incorrect", from(i)...), 401)
	}
	c.is(c.form("/login", "alice", loginPassword, from(attemptLimit)...), 429)
}

func TestLimiterForgetsOldAttempts(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range attemptLimit {
		equal(t, "within the limit", l.take("alice", now), true)
	}
	equal(t, "within the window", l.take("alice", now.Add(attemptWindow-time.Second)), false)
	equal(t, "another after the window", l.take("bob", now.Add(attemptWindow)), true)
	equal(t, "entries", len(l.entries), 1)
	equal(t, "after the window", l.take("alice", now.Add(attemptWindow)), true)
}

func TestOnlyCheckedPasswordsCount(t *testing.T) {
	l, now := newLimiter(), time.Now()
	l.take("alice", now)
	l.take("alice", now)
	l.giveBack("alice")
	equal(t, "attempts", l.entries["alice"].count, 1)

	c := accountsClient(t, Local)
	s := &accounts{base: c.app, store: c.db, limits: newLimiter()}
	c.handler = http.HandlerFunc(s.signIn)
	c.is(c.form("/login", "alice", "incorrect"), 401)
	c.db.Close()
	c.is(c.form("/login", "alice", loginPassword), 503)
	c.is(c.form("/login", "bob", loginPassword), 503)
	equal(t, "attempts of alice", s.limits.entries["alice"].count, 1)
	equal(t, "usernames", len(s.limits.entries), 1)
}

func TestSignInsAtOnceAreLimited(t *testing.T) {
	c := accountsClient(t, Local)
	c.signUp("alice")
	var wait sync.WaitGroup
	statuses := make([]int, 3*attemptLimit)
	for i := range statuses {
		wait.Go(func() { statuses[i] = c.form("/login", "alice", "incorrect").status })
	}
	wait.Wait()
	checked := 0
	for _, status := range statuses {
		if status == http.StatusUnauthorized {
			checked++
		}
	}
	equal(t, "passwords checked", checked, attemptLimit)
}

func TestStoreFailureIsReported(t *testing.T) {
	c := accountsClient(t, Local)
	session := c.signUp("alice")
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", session...), 503)
	res := c.form("/login", "alice", loginPassword)
	c.is(res, 503)
	equal(t, "cookie", res.header.Get("Set-Cookie"), "")
}
