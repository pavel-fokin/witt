package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pavel-fokin/witt/internal/db"
)

const (
	sessionCookie      = "__Host-witt_session"
	sessionAge         = 24 * time.Hour
	loginLimit         = 10
	loginWindow        = time.Minute
	loginBodySize      = 4096
	sessionUnavailable = "Could not access your session. Try again."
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
	store    *db.DB

	mu           sync.Mutex
	failures     int
	failuresTill time.Time
}

// NewLogin enables hosted sign-in only when all three settings are supplied.
func NewLogin(host, username, password string, store *db.DB) (*Login, error) {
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
	if store == nil {
		return nil, errors.New("hosted sign-in requires a database")
	}
	return &Login{
		host:     host,
		username: sha256.Sum256([]byte(username)),
		password: sha256.Sum256([]byte(password)),
		store:    store,
	}, nil
}

func (l *Login) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signedIn, err := l.signedIn(r)
		if err != nil {
			log.Printf("check session: %v", err)
			write(w, http.StatusServiceUnavailable, errorJSON{sessionUnavailable})
			return
		}
		if signedIn {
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

func (l *Login) signedIn(r *http.Request) (bool, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return false, nil
	}
	return l.store.HasSession(r.Context(), l.tokenHash(cookie.Value), time.Now())
}

// tokenHash binds the stored hash to the configured credentials.
func (l *Login) tokenHash(token string) []byte {
	mac := hmac.New(sha256.New, l.password[:])
	mac.Write(l.username[:])
	mac.Write([]byte(token))
	return mac.Sum(nil)
}

func (l *Login) show(w http.ResponseWriter, r *http.Request) {
	signedIn, err := l.signedIn(r)
	if err != nil {
		log.Printf("check session: %v", err)
		renderLogin(w, http.StatusServiceUnavailable, sessionUnavailable)
		return
	}
	if signedIn {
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
	now := time.Now()
	switch status := l.checkAttempt(matches == 1, now); status {
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", "60")
		renderLogin(w, status, "Too many attempts. Try again in a minute.")
		return
	case http.StatusUnauthorized:
		renderLogin(w, status, "Username or password is incorrect.")
		return
	}
	token := rand.Text()
	if err := l.store.CreateSession(r.Context(), l.tokenHash(token), now, now.Add(sessionAge)); err != nil {
		log.Printf("create session: %v", err)
		renderLogin(w, http.StatusServiceUnavailable, sessionUnavailable)
		return
	}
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

func (l *Login) checkAttempt(matches bool, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.failuresTill) {
		l.failuresTill = now.Add(loginWindow)
		l.failures = 0
	}
	if l.failures >= loginLimit {
		return http.StatusTooManyRequests
	}
	if !matches {
		l.failures++
		return http.StatusUnauthorized
	}
	l.failures = 0
	return http.StatusOK
}

func renderLogin(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = loginPage.Execute(w, message)
}
