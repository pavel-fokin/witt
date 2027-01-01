package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	neturl "net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// serving is a running `witt serve`.
type serving struct {
	cmd    *exec.Cmd
	url    string
	stderr *bytes.Buffer
}

// serve starts witt serve with the options and reads the address it prints.
func (c *cli) serve(args ...string) *serving {
	c.t.Helper()
	s, err := c.tryServe(args...)
	if err != nil {
		c.t.Fatal(err)
	}
	return s
}

// serveAtFreeAddr is serve for the hosted server, which prints its public
// address, not where it listens: at an address of this computer, which it
// returns.
func (c *cli) serveAtFreeAddr() (*serving, string) {
	c.t.Helper()
	for try := 1; ; try++ {
		addr := freeAddr(c.t)
		s, err := c.tryServe("--addr", addr)
		if err == nil {
			return s, addr
		}
		// Another test may have taken the port since it was free.
		if try == 10 || !strings.Contains(err.Error(), "address already in use") {
			c.t.Fatal(err)
		}
	}
}

// tryServe is serve that returns why the server did not start.
func (c *cli) tryServe(args ...string) (*serving, error) {
	c.t.Helper()
	program, err := os.Executable()
	if err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command(program, append([]string{"serve"}, args...)...)
	cmd.Dir = c.home
	cmd.Env = c.env
	s := &serving{cmd: cmd, stderr: &bytes.Buffer{}}
	cmd.Stderr = s.stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		c.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { cmd.Process.Kill() })
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		cmd.Wait() // so that all of stderr is there
		return nil, fmt.Errorf("no address printed: %w: %s", err, s.stderr)
	}
	url, found := strings.CutPrefix(strings.TrimSpace(line), "witt is at ")
	if !found {
		c.t.Fatalf("first line is %q, want the address", line)
	}
	s.url = url
	return s, nil
}

// stop interrupts the server and checks that it exits without an error.
func (s *serving) stop(t *testing.T, signal os.Signal) {
	t.Helper()
	// A connection that the client has dialed and not used would keep the server
	// from stopping in time.
	http.DefaultClient.CloseIdleConnections()
	if err := s.cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	if err := s.cmd.Wait(); err != nil {
		t.Errorf("serve ends with %v: %s", err, s.stderr)
	}
}

// signUp makes an account on the server from this computer, which claims the
// notes of the CLI, and returns a client that is signed in.
func signUp(t *testing.T, url string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	res, err := client.PostForm(url+"/signup", neturl.Values{"username": {"pavel"}, "password": {"example password +&"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	equal(t, "sign-up status", res.StatusCode, 200) // the redirect to the page
	return client
}

func TestServe(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Served\n")
	s := c.serve("--addr", "127.0.0.1:0")
	if !strings.HasPrefix(s.url, "http://127.0.0.1:") || strings.HasSuffix(s.url, ":0") {
		t.Errorf("address = %q, want one with the real port", s.url)
	}

	client := signUp(t, s.url)
	res, err := client.Get(s.url + "/api/notes/" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var note struct{ Title string }
	if err := json.NewDecoder(res.Body).Decode(&note); err != nil || res.StatusCode != 200 || note.Title != "Served" {
		t.Errorf("note = %+v, %d, %v", note, res.StatusCode, err)
	}
	s.stop(t, syscall.SIGINT)
	equal(t, "warning", s.stderr.String(), "")
}

func TestServeStopsOnTerminate(t *testing.T) {
	c := newCLI(t)
	c.serve("--addr", "127.0.0.1:0").stop(t, syscall.SIGTERM)
}

func TestServeMakesRevisionsFromTheWeb(t *testing.T) {
	c := newCLI(t)
	s := c.serve("--addr", "127.0.0.1:0")
	res, err := signUp(t, s.url).Post(s.url+"/api/notes", "application/json", strings.NewReader(`{"content":"from the web"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	equal(t, "status", res.StatusCode, 201)
	s.stop(t, syscall.SIGINT)
	equal(t, "sources", c.query(`SELECT group_concat(source) FROM events`), "web")

	id := c.create("from the CLI")
	equal(t, "cli source", c.query(`SELECT source FROM events WHERE subject_id = (SELECT id FROM notes WHERE short_id = ?)`, id), "cli")
	lacks(t, c.witt("", "history", id), "cli")
}

func TestServeWarnsAboutTheNetwork(t *testing.T) {
	c := newCLI(t)
	s := c.serve("--addr", "0.0.0.0:0")
	if !strings.HasPrefix(s.url, "http://localhost:") {
		t.Errorf("address = %q, want localhost", s.url)
	}
	s.stop(t, syscall.SIGINT)
	contains(t, s.stderr.String(), "anyone on the network")
	contains(t, s.stderr.String(), "create an account")
}

func TestServeRefuses(t *testing.T) {
	c := newCLI(t)
	c.refuses("", "serve", "extra")
	c.refuses("", "serve", "--addr")
	c.refuses("", "serve", "--addr", "not an address")
}

const envPassword = "an example password +&"

// signIn signs in on the server and returns the status of the user's page.
func signIn(t *testing.T, url, username, password string) int {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	res, err := client.PostForm(url+"/login", neturl.Values{"username": {username}, "password": {password}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	res, err = client.Get(url + "/api/user")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// apiUser returns the status of /api/user with the token and, when it is 200,
// the username.
func apiUser(t *testing.T, url, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url+"/api/user", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var user struct{ Username string }
	json.NewDecoder(res.Body).Decode(&user)
	return res.StatusCode, user.Username
}

func TestServeAppliesLoginVariables(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Mine\n")
	c.setenv("WITT_LOGIN_USER", "Pavel")
	c.setenv("WITT_LOGIN_PASSWORD", envPassword)
	s := c.serve("--addr", "127.0.0.1:0")
	equal(t, "sign-in", signIn(t, s.url, "pavel", envPassword), 200)
	equal(t, "wrong password", signIn(t, s.url, "pavel", "another password"), 401)
	s.stop(t, syscall.SIGINT)
	equal(t, "warning", s.stderr.String(), "")
	contains(t, c.witt("", "read", id), "Mine") // the CLI's notes are the account's
	equal(t, "owner", c.query(`SELECT username FROM users`), "pavel")

	// Once the account has a password, the variables are not read.
	c.setenv("WITT_LOGIN_PASSWORD", "a different password")
	s = c.serve("--addr", "127.0.0.1:0")
	equal(t, "old password", signIn(t, s.url, "pavel", envPassword), 200)
	equal(t, "new password", signIn(t, s.url, "pavel", "a different password"), 401)
	s.stop(t, syscall.SIGINT)
	contains(t, s.stderr.String(), "no longer read")
}

func TestServeWantsBothLoginVariables(t *testing.T) {
	for _, name := range []string{"WITT_LOGIN_USER", "WITT_LOGIN_PASSWORD"} {
		t.Run(name, func(t *testing.T) {
			c := newCLI(t)
			c.setenv(name, "pavel")
			contains(t, c.refuses("", "serve", "--addr", "127.0.0.1:0"), "go together")
		})
	}
}

func TestServeRefusesBadCredentials(t *testing.T) {
	c := newCLI(t)
	c.setenv("WITT_LOGIN_USER", "-pavel")
	c.setenv("WITT_LOGIN_PASSWORD", envPassword)
	contains(t, c.refuses("", "serve", "--addr", "127.0.0.1:0"), "username")
}

func TestServeNamesTheBadLoginVariable(t *testing.T) {
	c := newCLI(t)
	c.setenv("WITT_LOGIN_USER", "pavel.fokin")
	c.setenv("WITT_LOGIN_PASSWORD", envPassword)
	contains(t, c.refuses("", "serve", "--addr", "127.0.0.1:0"), "WITT_LOGIN_USER")
}

func TestServeToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef-token"
	c := newCLI(t)
	c.setenv("WITT_LOGIN_USER", "pavel")
	c.setenv("WITT_LOGIN_PASSWORD", envPassword)
	c.setenv("WITT_API_TOKEN", token)
	s := c.serve("--addr", "127.0.0.1:0")
	status, username := apiUser(t, s.url, token)
	equal(t, "status", status, 200)
	equal(t, "token's user", username, "pavel")
	status, _ = apiUser(t, s.url, token+"x")
	equal(t, "other token", status, 401)
	s.stop(t, syscall.SIGINT)

	// Without the variable the token no longer works.
	c.setenv("WITT_API_TOKEN", "")
	s = c.serve("--addr", "127.0.0.1:0")
	status, _ = apiUser(t, s.url, token)
	equal(t, "removed token", status, 401)
	s.stop(t, syscall.SIGINT)
}

func TestServeKeepsTheTokensMadeOnThePage(t *testing.T) {
	c := newCLI(t)
	s := c.serve("--addr", "127.0.0.1:0")
	res, err := signUp(t, s.url).Post(s.url+"/api/tokens", "application/json", strings.NewReader(`{"name":"claude"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var made struct{ Token string }
	if err := json.NewDecoder(res.Body).Decode(&made); err != nil {
		t.Fatal(err)
	}
	s.stop(t, syscall.SIGINT)

	// Each start sets or removes the token of the environment, and only that.
	for _, value := range []string{"0123456789abcdef0123456789abcdef-token", ""} {
		c.setenv("WITT_API_TOKEN", value)
		s = c.serve("--addr", "127.0.0.1:0")
		status, username := apiUser(t, s.url, made.Token)
		equal(t, "status", status, 200)
		equal(t, "token's user", username, "pavel")
		s.stop(t, syscall.SIGINT)
	}
}

func TestServeRefusesBadToken(t *testing.T) {
	for _, variable := range []string{"WITT_API_TOKEN", "WITT_SYNC_TOKEN"} {
		for _, token := range []string{"too short", "0123456789abcdef0123456789abcdef with spaces", "0123456789abcdef0123456789abcdéf"} {
			t.Run(variable+" "+token, func(t *testing.T) {
				c := newCLI(t)
				c.setenv(variable, token)
				contains(t, c.refuses("", "serve", "--addr", "127.0.0.1:0"), variable)
			})
		}
	}
}

// freeAddr returns a local address that nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	return listener.Addr().String()
}

// status returns that of a request with the token, as a proxy passes it to the
// hosted server.
func status(t *testing.T, url, path, token string) int {
	t.Helper()
	req, err := http.NewRequest("GET", url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "witt.example.com"
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestServeSyncToken(t *testing.T) {
	const api, sync = "0123456789abcdef0123456789abcdef-api", "0123456789abcdef0123456789abcdef-sync"
	c := newCLI(t)
	c.setenv("WITT_PUBLIC_HOST", "witt.example.com")
	// serving checks what each token opens with the variables of these values.
	serving := func(apiValue, syncValue string, check func(url string)) {
		t.Helper()
		c.setenv("WITT_API_TOKEN", apiValue)
		c.setenv("WITT_SYNC_TOKEN", syncValue)
		s, addr := c.serveAtFreeAddr()
		check("http://" + addr)
		s.stop(t, syscall.SIGINT)
	}
	serving(api, sync, func(url string) {
		equal(t, "API token on the notes", status(t, url, "/api/notes", api), 200)
		equal(t, "API token on the events", status(t, url, "/api/events", api), 401)
		equal(t, "sync token on the events", status(t, url, "/api/events", sync), 200)
		equal(t, "sync token on the notes", status(t, url, "/api/notes", sync), 401)
	})

	// Equal values: it does not start, and the tokens stay as they were.
	const tokens = `SELECT group_concat(scope || hex(token_hash), ';' ORDER BY scope) FROM tokens`
	before := c.query(tokens)
	c.setenv("WITT_API_TOKEN", sync)
	contains(t, c.refuses("", "serve", "--addr", "127.0.0.1:0"), "WITT_API_TOKEN and WITT_SYNC_TOKEN must differ")
	equal(t, "tokens", c.query(tokens), before)

	// The values change places.
	serving(sync, api, func(url string) {
		equal(t, "new API token", status(t, url, "/api/notes", sync), 200)
		equal(t, "new sync token", status(t, url, "/api/events", api), 200)
		equal(t, "old sync token on the events", status(t, url, "/api/events", sync), 401)
	})

	// Without the variable the token no longer works, and the other one does.
	serving(api, "", func(url string) {
		equal(t, "removed sync token", status(t, url, "/api/events", sync), 401)
		equal(t, "API token", status(t, url, "/api/notes", api), 200)
	})
	serving("", sync, func(url string) {
		equal(t, "removed API token", status(t, url, "/api/notes", api), 401)
		equal(t, "sync token", status(t, url, "/api/events", sync), 200)
	})
}
