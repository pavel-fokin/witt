package server

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	loginHost     = "witt-production.up.railway.app"
	loginPassword = "example password +&"
)

func hostedClient(t *testing.T, path, password, token string) (*client, *Login) {
	t.Helper()
	c := newClientAt(t, built, path)
	login, err := NewLogin(loginHost, "owner", password, token, c.db)
	if err != nil {
		t.Fatal(err)
	}
	c.handler = New(c.app, built, login)
	return c, login
}

func TestHostedIconsArePublic(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, "")
	host := []string{"Host", loginHost}
	for path, contentType := range map[string]string{"/manifest.webmanifest": "application/manifest+json", "/apple-touch-icon.png": "image/png"} {
		res := c.send("GET", path, "", host...)
		c.is(res, 200)
		equal(t, path+" content type", res.header.Get("Content-Type"), contentType)
	}
	c.is(c.send("GET", "/icon-512.png", "", host...), 404)
	c.is(c.send("GET", "/", "", host...), 303)
}

func TestHostedSignIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	c, _ := hostedClient(t, path, loginPassword, "")
	host := []string{"Host", loginHost}
	c.refused(c.send("GET", "/", "", "Host", "localhost"), 403)
	c.refused(c.send("GET", "/login", "", "Host", "other.up.railway.app"), 403)
	c.refused(c.send("GET", "/", "", "Host", "other.up.railway.app", "X-Forwarded-Host", loginHost), 403)
	c.refused(c.send("GET", "/api/notes", "", host...), 401)
	c.refused(c.send("POST", "/api/notes", `{"content":"blocked"}`, host...), 401)
	res := c.send("GET", "/", "", host...)
	c.is(res, 303)
	equal(t, "login redirect", res.header.Get("Location"), "/login")
	res = c.send("GET", "/login", "", host...)
	c.is(res, 200)
	equal(t, "login content type", res.header.Get("Content-Type"), "text/html; charset=utf-8")
	equal(t, "login cache control", res.header.Get("Cache-Control"), "no-store")

	body := url.Values{"username": {"owner"}, "password": {loginPassword}}.Encode()
	post := []string{"Host", loginHost, "Content-Type", "application/x-www-form-urlencoded"}
	c.refused(c.send("POST", "/login", body, append(post, "Origin", "https://elsewhere.example")...), 403)
	res = c.send("POST", "/login", body, append(post, "Origin", "https://"+loginHost)...)
	c.is(res, 303)
	equal(t, "successful redirect", res.header.Get("Location"), "/")
	cookie, err := http.ParseSetCookie(res.header.Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "cookie name", cookie.Name, sessionCookie)
	equal(t, "cookie domain", cookie.Domain, "")
	equal(t, "cookie path", cookie.Path, "/")
	equal(t, "cookie lifetime", cookie.MaxAge, int(sessionAge.Seconds()))
	equal(t, "secure cookie", cookie.Secure, true)
	equal(t, "HTTP-only cookie", cookie.HttpOnly, true)
	equal(t, "SameSite cookie", cookie.SameSite, http.SameSiteLaxMode)

	signedIn := []string{"Host", loginHost, "Cookie", cookie.Name + "=" + cookie.Value}
	c.is(c.send("GET", "/", "", signedIn...), 200)
	c.is(c.send("GET", "/api/notes", "", signedIn...), 200)
	c.refused(c.send("POST", "/api/notes", `{"content":"blocked"}`, append(signedIn, "Origin", "https://elsewhere.example")...), 403)
	c.is(c.send("POST", "/api/notes", `{"content":"allowed"}`, append(signedIn, "Origin", "https://"+loginHost)...), 201)
	equal(t, "authenticated API cache control", c.send("GET", "/api/notes", "", signedIn...).header.Get("Cache-Control"), "no-store")

	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", signedIn...), 503)
	res = c.send("POST", "/login", body, post...)
	c.is(res, 503)
	equal(t, "cookie on failed session write", res.header.Get("Set-Cookie"), "")

	c, _ = hostedClient(t, path, loginPassword, "")
	c.is(c.send("GET", "/", "", signedIn...), 200)
	c.is(c.send("GET", "/api/notes", "", signedIn...), 200)

	c, login := hostedClient(t, path, "a different password", "")
	c.refused(c.send("GET", "/api/notes", "", signedIn...), 401)

	now := time.Now()
	if err := c.db.CreateSession(t.Context(), login.tokenHash("expired"), now.Add(-sessionAge), now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", "Host", loginHost, "Cookie", sessionCookie+"=expired"), 401)
}

func TestHostedSignInLimitsAttempts(t *testing.T) {
	c, login := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, "")
	post := []string{"Host", loginHost, "Content-Type", "application/x-www-form-urlencoded"}
	for i := 0; i < loginLimit; i++ {
		res := c.send("POST", "/login", "username=owner&password=incorrect", post...)
		c.is(res, 401)
		equal(t, "cookie for incorrect credentials", res.header.Get("Set-Cookie"), "")
	}
	good := url.Values{"username": {"owner"}, "password": {loginPassword}}.Encode()
	c.is(c.send("POST", "/login", good, post...), 429)
	login.failuresTill = time.Now().Add(-time.Second)
	c.is(c.send("POST", "/login", good, post...), 303)
}

func TestHostedSignInRequiresCompleteConfig(t *testing.T) {
	for _, host := range []string{"", "https://" + loginHost, "127.0.0.1", loginHost + ":443"} {
		if _, err := NewLogin(host, "owner", loginPassword, "", nil); err == nil {
			t.Errorf("host %q unexpectedly accepted", host)
		}
	}
	if _, err := NewLogin(loginHost, "", "", "", nil); err == nil {
		t.Fatal("public host accepted without credentials")
	}
}

const testToken = "0123456789abcdef0123456789abcdef-token"

func TestAPIToken(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, testToken)
	bearer := func(header string) []string { return []string{"Host", loginHost, "Authorization", header} }
	valid := bearer("Bearer " + testToken)

	created := c.is(c.send("POST", "/api/notes", `{"content":"from a program"}`, valid...), 201)
	id := created["id"].(string)
	c.is(c.send("GET", "/api/notes", "", valid...), 200)
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"changed","revision":1}`, bearer("bearer "+testToken)...), 200)
	revisions := c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", valid...), 200)
	equal(t, "source", revisions[0]["source"], any("api"))
	equal(t, "token API cache control", c.send("GET", "/api/notes", "", valid...).header.Get("Cache-Control"), "no-store")

	for _, header := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "Bearer " + testToken + "x", "Basic " + testToken, testToken} {
		res := c.send("GET", "/api/notes/"+id, "", bearer(header)...)
		c.refused(res, 401)
		equal(t, "challenge", res.header.Get("WWW-Authenticate"), `Bearer realm="witt"`)
		if strings.Contains(res.body, testToken) {
			t.Errorf("token in the answer to %q", header)
		}
	}
	c.refused(c.send("POST", "/api/notes", `{"content":"blocked"}`, bearer("Bearer wrong")...), 401)
	c.refused(c.send("GET", "/api/notes", "", "Host", loginHost), 401)
	c.refused(c.send("GET", "/api/notes", "", "Host", "localhost", "Authorization", "Bearer "+testToken), 403)
	c.is(c.send("GET", "/", "", valid...), 303)

	body := url.Values{"username": {"owner"}, "password": {loginPassword}}.Encode()
	res := c.send("POST", "/login", body, "Host", loginHost, "Content-Type", "application/x-www-form-urlencoded")
	cookie, err := http.ParseSetCookie(res.header.Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	session := []string{"Host", loginHost, "Cookie", cookie.Name + "=" + cookie.Value}
	c.is(c.send("PUT", "/api/notes/"+id, `{"content":"by hand","revision":2}`, session...), 200)
	revisions = c.list(c.send("GET", "/api/notes/"+id+"/revisions", "", session...), 200)
	equal(t, "session source", revisions[0]["source"], any("web"))
	c.refused(c.send("GET", "/api/notes", "", append(session, "Authorization", "Bearer wrong")...), 401)
}

func TestAPITokenAppendKeepsSource(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, testToken)
	valid := []string{"Host", loginHost, "Authorization", "Bearer " + testToken}
	c.is(c.send("POST", "/api/notes/abc234/revisions", revisionsBody(0, "from the CLI"), valid...), 201)
	history := c.list(c.send("GET", "/api/notes/abc234/history", "", valid...), 200)
	equal(t, "source", history[0]["source"], any("cli"))
}

func TestAPITokenNeedsConfig(t *testing.T) {
	c, _ := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword, "")
	c.refused(c.send("GET", "/api/notes", "", "Host", loginHost, "Authorization", "Bearer "), 401)

	for _, token := range []string{"too short", strings.Repeat("a", 31), strings.Repeat("a", 32) + " b", strings.Repeat("a", 32) + "é"} {
		if _, err := NewLogin(loginHost, "owner", loginPassword, token, nil); err == nil {
			t.Errorf("token %q unexpectedly accepted", token)
		}
	}
	if _, err := NewLogin("", "", "", testToken, nil); err == nil {
		t.Error("token accepted without hosted sign-in")
	}
}
