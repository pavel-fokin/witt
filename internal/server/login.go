package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	sessionCookie = "__Host-witt_session"
	sessionAge    = 24 * time.Hour
	loginLimit    = 10
	loginWindow   = time.Minute
	loginBodySize = 4096
)

//go:embed login.html
var loginHTML string

var loginPage = template.Must(template.New("login").Parse(loginHTML))

var publicHostname = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

// Login holds the credentials and sessions for a single hosted account.
type Login struct {
	host     string
	username [sha256.Size]byte
	password [sha256.Size]byte

	mu           sync.Mutex
	sessions     map[string]time.Time
	failures     int
	failuresTill time.Time
}

// NewLogin enables hosted sign-in only when all three settings are supplied.
func NewLogin(host, username, password string) (*Login, error) {
	if host == "" && username == "" && password == "" {
		return nil, nil
	}
	if strings.TrimSpace(username) == "" || password == "" || host == "" {
		return nil, errors.New("set WITT_PUBLIC_HOST, WITT_LOGIN_USER and WITT_LOGIN_PASSWORD together")
	}
	if len(host) > 253 || !publicHostname.MatchString(host) || allowedHost(host) {
		return nil, errors.New("WITT_PUBLIC_HOST must be a domain name without a scheme, port or path")
	}
	if utf8.RuneCountInString(password) < 15 || strings.TrimSpace(password) == "" {
		return nil, errors.New("WITT_LOGIN_PASSWORD must be at least 15 characters")
	}
	form := url.Values{"username": {username}, "password": {password}}
	if strings.ContainsAny(username, "\r\n") || strings.ContainsAny(password, "\r\n") || len(form.Encode()) > loginBodySize {
		return nil, errors.New("the hosted username and password must fit in a single-line input and a 4 KB form")
	}
	return &Login{
		host:     host,
		username: sha256.Sum256([]byte(username)),
		password: sha256.Sum256([]byte(password)),
		sessions: make(map[string]time.Time),
	}, nil
}

func (l *Login) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.signedIn(r) {
			next.ServeHTTP(w, r)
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

func (l *Login) signedIn(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Now().Before(l.sessions[cookie.Value])
}

func (l *Login) show(w http.ResponseWriter, r *http.Request) {
	if l.signedIn(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	renderLogin(w, http.StatusOK, "")
}

func (l *Login) signIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, loginBodySize)
	if err := r.ParseForm(); err != nil {
		renderLogin(w, http.StatusBadRequest, "Could not read the form. Try again.")
		return
	}
	name := sha256.Sum256([]byte(r.PostForm.Get("username")))
	password := sha256.Sum256([]byte(r.PostForm.Get("password")))
	matches := subtle.ConstantTimeCompare(name[:], l.username[:]) & subtle.ConstantTimeCompare(password[:], l.password[:])
	token, status := l.startSession(matches == 1, time.Now())
	switch status {
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", "60")
		renderLogin(w, status, "Too many attempts. Try again in a minute.")
	case http.StatusUnauthorized:
		renderLogin(w, status, "Username or password is incorrect.")
	case http.StatusOK:
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    token,
			Path:     "/",
			MaxAge:   int(sessionAge.Seconds()),
			Secure:   true,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (l *Login) startSession(matches bool, now time.Time) (string, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.failuresTill) {
		l.failuresTill = now.Add(loginWindow)
		l.failures = 0
	}
	if l.failures >= loginLimit {
		return "", http.StatusTooManyRequests
	}
	if !matches {
		l.failures++
		return "", http.StatusUnauthorized
	}
	l.failures = 0
	for token, expiry := range l.sessions {
		if !now.Before(expiry) {
			delete(l.sessions, token)
		}
	}
	token := rand.Text()
	l.sessions[token] = now.Add(sessionAge)
	return token, http.StatusOK
}

func renderLogin(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = loginPage.Execute(w, message)
}
