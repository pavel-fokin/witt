package server

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"
)

const (
	loginHost     = "witt-production.up.railway.app"
	loginPassword = "example password +&"
)

func hostedClient(t *testing.T, path, password string) (*client, *Login) {
	t.Helper()
	c := newClientAt(t, built, path)
	login, err := NewLogin(loginHost, "owner", password, c.db)
	if err != nil {
		t.Fatal(err)
	}
	c.handler = New(c.app, built, login)
	return c, login
}

func TestHostedSignIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	c, _ := hostedClient(t, path, loginPassword)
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

	c, _ = hostedClient(t, path, loginPassword)
	c.is(c.send("GET", "/", "", signedIn...), 200)
	c.is(c.send("GET", "/api/notes", "", signedIn...), 200)

	c, login := hostedClient(t, path, "a different password")
	c.refused(c.send("GET", "/api/notes", "", signedIn...), 401)

	now := time.Now()
	if err := c.db.CreateSession(t.Context(), login.tokenHash("expired"), now.Add(-sessionAge), now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	c.refused(c.send("GET", "/api/notes", "", "Host", loginHost, "Cookie", sessionCookie+"=expired"), 401)
}

func TestHostedSignInLimitsAttempts(t *testing.T) {
	c, login := hostedClient(t, filepath.Join(t.TempDir(), "test.db"), loginPassword)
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
	c := newClient(t, built)
	for _, host := range []string{"", "https://" + loginHost, "127.0.0.1", loginHost + ":443"} {
		if _, err := NewLogin(host, "owner", loginPassword, c.db); err == nil {
			t.Errorf("host %q unexpectedly accepted", host)
		}
	}
	if _, err := NewLogin(loginHost, "", "", c.db); err == nil {
		t.Fatal("public host accepted without credentials")
	}
}
