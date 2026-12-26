package server

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"html/template"
	"log"
	"net"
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
	sessionAge         = 24 * time.Hour
	attemptLimit       = 10
	attemptWindow      = time.Minute
	sessionUnavailable = "Could not access your session. Try again."
)

//go:embed login.html
var formHTML string

var formPage = template.Must(template.New("form").Parse(formHTML))

var publicHostname = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

// form is a page with a username and a password, and a link to the other.
type form struct {
	Title, Action, Autocomplete, OtherText, OtherHref string
	Message                                           string
}

var (
	signInForm = form{Title: "Sign in", Action: "/login", Autocomplete: "current-password", OtherText: "Create an account", OtherHref: "/signup"}
	signUpForm = form{Title: "Sign up", Action: "/signup", Autocomplete: "new-password", OtherText: "Sign in to an account", OtherHref: "/login"}
)

func renderForm(w http.ResponseWriter, status int, f form, message string) {
	f.Message = message
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = formPage.Execute(w, f)
}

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

// useToken returns the user of the token of the scope in the Authorization
// header, and the name of the token, or core.ErrNotFound.
func (s *accounts) useToken(r *http.Request, scope string) (user core.User, name string, err error) {
	scheme, token, cut := strings.Cut(r.Header.Get("Authorization"), " ")
	if !cut || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return core.User{}, "", core.ErrNotFound
	}
	return s.store.UseToken(r.Context(), db.HashToken(token), scope, time.Now())
}

// protectAPI serves a request that has an API token with byToken, and leaves
// one without an Authorization header to protect, which serves it with
// bySession if it has a session. A request with the header is judged by it
// alone.
func (s *accounts) protectAPI(bySession, byToken http.Handler) http.Handler {
	bySession = s.protect(bySession)
	byToken = s.protectToken(db.ScopeAPI, "API", byToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, found := r.Header["Authorization"]; !found {
			bySession.ServeHTTP(w, r)
			return
		}
		byToken.ServeHTTP(w, r)
	})
}

// protectToken serves a request that has a token of the scope as the user of the
// token, with the name of the token as the author, and refuses any other: a
// session does not count.
func (s *accounts) protectToken(scope, name string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, agent, err := s.useToken(r, scope)
		if errors.Is(err, core.ErrNotFound) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="witt"`)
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

func hostedHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		next.ServeHTTP(w, r)
	})
}

// showForm serves a sign-in or sign-up page, or sends a person who is signed in
// to the notes.
func (s *accounts) showForm(f form) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, found, err := s.sessionUser(r)
		if err != nil {
			log.Printf("check session: %v", err)
			renderForm(w, http.StatusServiceUnavailable, f, sessionUnavailable)
			return
		}
		if found {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		renderForm(w, http.StatusOK, f, "")
	}
}

// readForm returns the username and password that a page posted.
func readForm(w http.ResponseWriter, r *http.Request, f form) (username, password string, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, app.MaxFormSize)
	if err := r.ParseForm(); err != nil {
		renderForm(w, http.StatusBadRequest, f, "Could not read the form. Try again.")
		return "", "", false
	}
	return r.PostForm.Get("username"), r.PostForm.Get("password"), true
}

func tooMany(w http.ResponseWriter, f form) {
	w.Header().Set("Retry-After", "60")
	renderForm(w, http.StatusTooManyRequests, f, "Too many attempts. Try again in a minute.")
}

func (s *accounts) signIn(w http.ResponseWriter, r *http.Request) {
	username, password, ok := readForm(w, r, signInForm)
	if !ok {
		return
	}
	key := attempt{strings.ToLower(username), s.address(r)}
	now := time.Now()
	if s.limits.blocked(key, now) {
		tooMany(w, signInForm)
		return
	}
	user, err := s.base.SignIn(r.Context(), username, password)
	if errors.Is(err, app.ErrBadLogin) {
		s.limits.fail(key, now)
		renderForm(w, http.StatusUnauthorized, signInForm, app.ErrBadLogin.Error())
		return
	}
	if err != nil {
		log.Printf("sign in: %v", err)
		renderForm(w, http.StatusServiceUnavailable, signInForm, sessionUnavailable)
		return
	}
	s.limits.reset(key)
	s.startSession(w, r, user, signInForm)
}

func (s *accounts) signUp(w http.ResponseWriter, r *http.Request) {
	username, password, ok := readForm(w, r, signUpForm)
	if !ok {
		return
	}
	key := attempt{"", s.address(r)}
	now := time.Now()
	if s.limits.blocked(key, now) {
		tooMany(w, signUpForm)
		return
	}
	s.limits.fail(key, now)
	user, err := s.base.SignUp(r.Context(), username, password, s.mayClaim(r))
	if e, ok := errors.AsType[core.Error](err); ok {
		renderForm(w, statusOf(e.Kind), signUpForm, e.Message)
		return
	}
	if err != nil {
		log.Printf("sign up: %v", err)
		renderForm(w, http.StatusServiceUnavailable, signUpForm, sessionUnavailable)
		return
	}
	s.startSession(w, r, user, signUpForm)
}

// startSession signs the user in and sends them to the notes.
func (s *accounts) startSession(w http.ResponseWriter, r *http.Request, user core.User, f form) {
	token, now := rand.Text(), time.Now()
	if err := s.store.CreateSession(r.Context(), db.HashToken(token), user.ID, now, now.Add(sessionAge)); err != nil {
		log.Printf("create session: %v", err)
		renderForm(w, http.StatusServiceUnavailable, f, sessionUnavailable)
		return
	}
	s.setCookie(w, token, int(sessionAge.Seconds()))
	http.Redirect(w, r, "/", http.StatusSeeOther)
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

// address returns the client's address. Behind the hosted proxy it is the last
// entry of X-Forwarded-For, which the proxy writes; a client can forge the
// entries before it.
func (s *accounts) address(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); s.hosted && forwarded != "" {
		if last := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:]); last != "" {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// mayClaim reports whether a sign-up may take the installation's user: not on
// the hosted server, and only from this computer.
func (s *accounts) mayClaim(r *http.Request) bool {
	if s.hosted {
		return false
	}
	addr, err := netip.ParseAddr(s.address(r))
	return err == nil && addr.Unmap().IsLoopback()
}

// attempt is who tries to sign in: the username, empty for a sign-up, and the
// client's address.
type attempt struct{ username, address string }

// limiter counts failures per attempt key within a window.
type limiter struct {
	mu      sync.Mutex
	entries map[attempt]failures
}

type failures struct {
	count int
	till  time.Time // the end of the window
}

func newLimiter() *limiter { return &limiter{entries: map[attempt]failures{}} }

// blocked reports whether the key has used up its failures. It also drops the
// entries whose window has passed.
func (l *limiter) blocked(key attempt, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, e := range l.entries {
		if !now.Before(e.till) {
			delete(l.entries, k)
		}
	}
	return l.entries[key].count >= attemptLimit
}

func (l *limiter) fail(key attempt, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if !now.Before(e.till) {
		e = failures{till: now.Add(attemptWindow)}
	}
	e.count++
	l.entries[key] = e
}

func (l *limiter) reset(key attempt) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
