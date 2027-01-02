package server

import (
	"crypto/rand"
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const (
	hostedCookie       = "__Host-witt_session"
	localCookie        = "witt_session"
	sessionAge         = 30 * 24 * time.Hour
	attemptLimit       = 10
	attemptWindow      = time.Minute
	sessionUnavailable = "Could not access your session. Try again."
)

//go:embed *.html
var pagesHTML embed.FS

var pageTemplates = template.Must(template.ParseFS(pagesHTML, "*.html"))

var publicHostname = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

// form is a page with a username and a password, and a link to the other.
type form struct {
	Title                           string // of the page and its button
	Heading, Action, Autocomplete   string
	NewAccount                      bool // whether it says the rules for a username and a password
	OtherText, OtherLink, OtherHref string
	App                             string // the app that waits for access, if one sent the person
	Invited                         bool   // whether the person came by the link of an invitation
	Message                         string
}

var (
	signInForm = form{Title: "Sign in", Heading: "Sign in to witt", Action: "/login", Autocomplete: "current-password",
		OtherText: "New to witt?", OtherLink: "Create an account", OtherHref: "/signup"}
	signUpForm = form{Title: "Create account", Heading: "Create your witt account", Action: "/signup", Autocomplete: "new-password", NewAccount: true,
		OtherText: "Already have an account?", OtherLink: "Sign in", OtherHref: "/login"}
)

func renderForm(w http.ResponseWriter, status int, f form, message string) {
	f.Message = message
	renderPage(w, status, "login.html", f, "'self'")
}

// renderPage writes a page made from a template. formAction are the sites that
// its form can send the person to, also by a redirect.
func renderPage(w http.ResponseWriter, status int, name string, data any, formAction string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; manifest-src 'self'; style-src 'unsafe-inline'; form-action "+formAction+"; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = pageTemplates.ExecuteTemplate(w, name, data)
}

// continuing returns the form for a request. If it came from the page where an
// app asks for access, see oauth, or from that of an invitation, the query that
// says so goes along from form to form, and after signing in the person is back
// there.
func (f form) continuing(r *http.Request) form {
	if f.Invited = invitedBy(r) != ""; f.Invited || asksForAccess(r) {
		f.Action += "?" + r.URL.RawQuery
		f.OtherHref += "?" + r.URL.RawQuery
	}
	if r.URL.Query().Get("client_id") == appID {
		f.App = appTitle
	}
	return f
}

// afterSignIn returns where a person who is signed in goes.
func afterSignIn(r *http.Request) string {
	if asksForAccess(r) {
		return authorizePath + "?" + r.URL.RawQuery
	}
	if token := invitedBy(r); token != "" {
		return invitePath + token
	}
	return "/"
}

func asksForAccess(r *http.Request) bool { return r.URL.Query().Has("client_id") }

// accounts signs people in and serves each request as its user.
type accounts struct {
	base   *app.App // the installation's user, for the others to be made from
	store  *db.DB
	hosted bool
	limits *limiter
}

func (s *accounts) cookieName() string {
	if s.hosted {
		return hostedCookie
	}
	return localCookie
}

// sessionUser returns the user of the request's session, if it has one.
func (s *accounts) sessionUser(r *http.Request) (user core.User, found bool, err error) {
	cookie, err := r.Cookie(s.cookieName())
	if err != nil {
		return core.User{}, false, nil
	}
	user, err = s.store.SessionUser(r.Context(), db.HashToken(cookie.Value), time.Now())
	if errors.Is(err, core.ErrNotFound) {
		return core.User{}, false, nil
	}
	return user, err == nil, err
}

// useToken returns the user of the token in the Authorization header, and the
// name of the token, or core.ErrNotFound if it has none of the scopes.
func (s *accounts) useToken(r *http.Request, scopes ...string) (user core.User, name string, err error) {
	scheme, token, cut := strings.Cut(r.Header.Get("Authorization"), " ")
	if !cut || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return core.User{}, "", core.ErrNotFound
	}
	return s.store.UseToken(r.Context(), db.HashToken(token), time.Now(), scopes...)
}

// protectAPI serves a request that has an API token with byToken, and leaves
// one without an Authorization header to protect, which serves it with
// bySession if it has a session. A request with the header is judged by it
// alone.
func (s *accounts) protectAPI(bySession, byToken http.Handler) http.Handler {
	bySession = s.protect(bySession)
	byToken = s.protectToken("API", bearerChallenge, byToken, db.ScopeAPI)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, found := r.Header["Authorization"]; !found {
			bySession.ServeHTTP(w, r)
			return
		}
		byToken.ServeHTTP(w, r)
	})
}

// bearerChallenge tells a program without a token that works to send one.
const bearerChallenge = `Bearer realm="witt"`

// protectToken serves a request that has a token of one of the scopes as the
// user of the token, with the name of the token as the author, and refuses any
// other with the challenge: a session does not count.
func (s *accounts) protectToken(name, challenge string, next http.Handler, scopes ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, agent, err := s.useToken(r, scopes...)
		if errors.Is(err, core.ErrNotFound) {
			w.Header().Set("WWW-Authenticate", challenge)
			write(w, http.StatusUnauthorized, errorJSON{"The " + name + " token is missing or incorrect."})
			return
		}
		if err != nil {
			log.Printf("check token: %v", err)
			write(w, http.StatusServiceUnavailable, errorJSON{sessionUnavailable})
			return
		}
		actor := core.Actor{Type: core.ActorAgent, ID: agent}
		next.ServeHTTP(w, withApp(r, s.base.ForUser(user).WithSource(core.SourceAPI).WithActor(actor)))
	})
}

// accountHeader is in the requests of the page: the id of the user whose page it
// is. The answer has it if the session is of another.
const accountHeader = "Witt-Account"

// protect serves a request with a session as its user, and sends one without
// to sign in.
func (s *accounts) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The first sync can give the installation's user another id at any
		// moment, so that one gets the base, which looks the id up in each
		// transaction. It is asked for first: after a change in between the two
		// differ, and the session has the new id.
		own, err := s.base.User(r.Context())
		var user core.User
		var found bool
		if err == nil {
			user, found, err = s.sessionUser(r)
		}
		if err != nil {
			log.Printf("check session: %v", err)
			write(w, http.StatusServiceUnavailable, errorJSON{sessionUnavailable})
			return
		}
		// The page of somebody who was signed in until another did in this browser.
		if of := r.Header.Get(accountHeader); found && of != "" && of != user.ID.String() {
			w.Header().Set(accountHeader, user.ID.String())
			write(w, http.StatusUnauthorized, errorJSON{"Another account is signed in in this browser. Load the page again."})
			return
		}
		if found {
			a := s.base
			if user.ID != own.ID {
				a = a.ForUser(user)
			}
			next.ServeHTTP(w, withApp(r, a))
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			write(w, http.StatusUnauthorized, errorJSON{"Sign in to continue."})
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

// landing serves the page that says what witt is to a person without a session,
// and the notes to one with it. mcpAddress is what an agent connects to.
func (s *accounts) landing(notes http.Handler, mcpAddress string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// An error is for the notes to answer: they ask for the session too.
		if _, found, err := s.sessionUser(r); found || err != nil {
			notes.ServeHTTP(w, r)
			return
		}
		renderPage(w, http.StatusOK, "landing.html", struct{ MCPAddress string }{mcpAddress}, "'none'")
	}
}

func hostedHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		next.ServeHTTP(w, r)
	})
}

// showForm serves a sign-in or sign-up page, or sends a person who is signed in
// on.
func (s *accounts) showForm(f form) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f := f.continuing(r)
		_, found, err := s.sessionUser(r)
		if err != nil {
			log.Printf("check session: %v", err)
			renderForm(w, http.StatusServiceUnavailable, f, sessionUnavailable)
			return
		}
		if found {
			http.Redirect(w, r, afterSignIn(r), http.StatusSeeOther)
			return
		}
		renderForm(w, http.StatusOK, f, "")
	}
}

// parseForm reads the form in the body of a request, up to a size.
func parseForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, app.MaxFormSize)
	return r.ParseForm()
}

// readForm returns the username and password that a page posted.
func readForm(w http.ResponseWriter, r *http.Request, f form) (username, password string, ok bool) {
	if err := parseForm(w, r); err != nil {
		renderForm(w, http.StatusBadRequest, f, "Could not read the form. Try again.")
		return "", "", false
	}
	return r.PostForm.Get("username"), r.PostForm.Get("password"), true
}

// unavailable answers a sign-in or a sign-up that failed on the server.
func unavailable(w http.ResponseWriter, f form, doing string, err error) {
	message := sessionUnavailable
	if errors.Is(err, app.ErrBusy) {
		message = "witt is busy. Try again in a moment."
	} else {
		log.Printf("%s: %v", doing, err)
	}
	renderForm(w, http.StatusServiceUnavailable, f, message)
}

func (s *accounts) signIn(w http.ResponseWriter, r *http.Request) {
	f := signInForm.continuing(r)
	username, password, ok := readForm(w, r, f)
	if !ok {
		return
	}
	username = strings.ToLower(username)
	if !s.limits.take(username, time.Now()) {
		w.Header().Set("Retry-After", "60")
		renderForm(w, http.StatusTooManyRequests, f, "Too many attempts. Try again in a minute.")
		return
	}
	user, err := s.base.SignIn(r.Context(), username, password)
	if errors.Is(err, app.ErrBadLogin) {
		renderForm(w, http.StatusUnauthorized, f, app.ErrBadLogin.Error())
		return
	}
	if err != nil {
		s.limits.giveBack(username)
		unavailable(w, f, "sign in", err)
		return
	}
	s.limits.reset(username)
	s.startSession(w, r, user, f)
}

// signUp makes an account. On the hosted server it never takes the
// installation's user: behind a proxy on the same computer, everyone seems to
// be there.
func (s *accounts) signUp(w http.ResponseWriter, r *http.Request) {
	f := signUpForm.continuing(r)
	username, password, ok := readForm(w, r, f)
	if !ok {
		return
	}
	user, err := s.base.SignUp(r.Context(), username, password, !s.hosted && fromThisComputer(r))
	if e, ok := errors.AsType[core.Error](err); ok {
		renderForm(w, statusOf(e.Kind), f, e.Message)
		return
	}
	if err != nil {
		unavailable(w, f, "sign up", err)
		return
	}
	s.startSession(w, r, user, f)
}

// startSession signs the user in and sends them on, see afterSignIn.
func (s *accounts) startSession(w http.ResponseWriter, r *http.Request, user core.User, f form) {
	token, now := rand.Text(), time.Now()
	if err := s.store.CreateSession(r.Context(), db.HashToken(token), user.ID, now, now.Add(sessionAge)); err != nil {
		log.Printf("create session: %v", err)
		renderForm(w, http.StatusServiceUnavailable, f, sessionUnavailable)
		return
	}
	s.setCookie(w, token, int(sessionAge.Seconds()))
	http.Redirect(w, r, afterSignIn(r), http.StatusSeeOther)
}

func (s *accounts) signOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(s.cookieName()); err == nil {
		if err := s.store.DeleteSession(r.Context(), db.HashToken(cookie.Value)); err != nil {
			log.Printf("delete session: %v", err)
			write(w, http.StatusServiceUnavailable, errorJSON{sessionUnavailable})
			return
		}
	}
	s.setCookie(w, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *accounts) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   s.hosted,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// fromThisComputer reports whether the connection itself is from this computer.
// Only such a sign-up may take the installation's user.
func fromThisComputer(r *http.Request) bool {
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && addr.Addr().Unmap().IsLoopback()
}

// limiter counts the attempts to sign in per username within a window. It does
// not look at where they come from: behind a proxy, only the proxy knows that.
type limiter struct {
	mu      sync.Mutex
	entries map[string]attempts
}

type attempts struct {
	count int
	till  time.Time // the end of the window
}

func newLimiter() *limiter { return &limiter{entries: map[string]attempts{}} }

// take counts an attempt for the username, or reports that it has used up its
// own. It is counted before the password is checked, or many at once would all
// pass. It also drops the entries whose window has passed.
func (l *limiter) take(username string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, e := range l.entries {
		if !now.Before(e.till) {
			delete(l.entries, k)
		}
	}
	e, found := l.entries[username]
	if !found {
		e.till = now.Add(attemptWindow)
	}
	if e.count >= attemptLimit {
		return false
	}
	e.count++
	l.entries[username] = e
	return true
}

// giveBack takes back an attempt whose password was not checked. A username
// without any other is forgotten, so that a flood of them does not pile up.
func (l *limiter) giveBack(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[username]
	if e.count <= 1 {
		delete(l.entries, username)
		return
	}
	e.count--
	l.entries[username] = e
}

// reset forgets the attempts for the username, after one that has succeeded.
func (l *limiter) reset(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, username)
}
