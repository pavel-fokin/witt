// Package server is the HTTP layer. It serves the JSON API and the web page.
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/db"
)

// publicFiles are served without a session: browsers fetch the manifest without
// cookies, and a phone fetches the icons when the page is added to its home screen.
var publicFiles = []string{"favicon.svg", "apple-touch-icon.png", "icon-192.png", "icon-512.png", "manifest.webmanifest"}

func init() {
	// Go does not know the type, and the manifest would be sent as text.
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		panic(err)
	}
}

// Mode says who the server is for, and so what it asks of a request.
type Mode int

const (
	// Desktop serves the installation's user without sign-in, to local names
	// only. It is for the desktop app's own window.
	Desktop Mode = iota
	// Local serves to local names only, and requires signing in. It is what
	// witt serve is without a public host.
	Local
	// Hosted serves only its public host, over HTTPS behind a proxy, and
	// requires signing in.
	Hosted
)

// Config is how a server is set up.
type Config struct {
	Mode  Mode
	Host  string // Hosted only: the domain name that it serves
	Store *db.DB // Local and Hosted: where sessions and tokens are kept
}

// New returns a handler that serves the API under /api and the files of
// frontend. A path that is not a file gets index.html, so that routes of the
// page work. The App is the one of the installation's user; with sign-in, each
// request is served as its own user.
//
// A signed-in request is by a session, or for the API by a token, whose
// revisions have the source api. A session and the desktop are a person, who
// alone deletes and restores notes. With sign-in there is also an MCP server
// at /mcp, for programs with a token alone. Only a hosted server lets an app ask
// for access to it, see oauth. Only a hosted server exchanges events, with the
// sync token alone, and New makes its Store the one that gives them their order.
func New(a *app.App, frontend fs.FS, cfg Config) (http.Handler, error) {
	r := chi.NewRouter()
	pages := http.Handler(page(frontend))
	var notes http.Handler
	var publicHost string
	if cfg.Mode == Desktop {
		notes = serveWith(api(true, nil), a)
	} else {
		if cfg.Store == nil {
			return nil, errors.New("a server with sign-in needs a store")
		}
		hosted := cfg.Mode == Hosted
		if hosted {
			if len(cfg.Host) > 253 || !publicHostname.MatchString(cfg.Host) || allowedHost(cfg.Host) {
				return nil, errors.New("WITT_PUBLIC_HOST must be a domain name without a scheme, port or path")
			}
			publicHost = cfg.Host
			r.Use(hostedHeaders)
		}
		acc := &accounts{base: a, store: cfg.Store, hosted: hosted, limits: newLimiter()}
		mcpChallenge := bearerChallenge
		if hosted {
			if err := cfg.Store.NumberEvents(context.Background()); err != nil {
				return nil, fmt.Errorf("put the events in order: %w", err)
			}
			r.Mount("/api/events", acc.protectToken("sync", bearerChallenge, events(), db.ScopeSync))
			o := newOAuth(acc, cfg.Host)
			o.routes(r)
			r.Get(invitePath+"{token}", acc.showInvite)
			r.Post(invitePath+"{token}", acc.acceptInvite)
			r.Get("/", acc.landing(acc.protect(pages), o.resource()))
			mcpChallenge = o.challenge()
		}
		r.Get("/login", acc.showForm(signInForm))
		r.Post("/login", acc.signIn)
		r.Get("/signup", acc.showForm(signUpForm))
		r.Post("/signup", acc.signUp)
		r.Post("/logout", acc.signOut)
		// What a client looks for and is not there must not look like the sign-in page.
		r.Handle("/.well-known/*", http.NotFoundHandler())
		r.Handle(mcpPath, acc.protectToken("API", mcpChallenge, mcpHandler(), db.ScopeAPI, db.ScopeMCP))
		notes = acc.protectAPI(api(true, acc), api(false, nil))
		pages = acc.protect(pages)
	}
	r.Mount("/api", notes)
	for _, name := range publicFiles {
		r.Get("/"+name, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, frontend, name) })
	}
	r.Method(http.MethodGet, "/*", pages)

	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forbidden(w, "Requests from other sites are not allowed.")
	}))
	return checkHost(protection.Handler(r), publicHost), nil
}

// serveWith serves requests with next as the user of the App.
func serveWith(next http.Handler, a *app.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, withApp(r, a))
	})
}

// checkHost protects local serving against DNS rebinding and restricts hosted
// serving to its configured HTTPS name.
func checkHost(next http.Handler, publicHost string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if publicHost != "" {
			if !strings.EqualFold(r.Host, publicHost) && !strings.EqualFold(r.Host, publicHost+":443") {
				forbidden(w, "This host is not allowed.")
				return
			}
		} else if !allowedHost(r.Host) {
			forbidden(w, "This host is not allowed. Use localhost or an IP address.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allowedHost reports whether a Host header, which may have a port, is
// localhost or an IP address literal, in brackets if it is IPv6.
func allowedHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Zone() != "" {
		return false
	}
	// Without brackets, an IPv6 address is not a valid Host.
	return !addr.Is6() || strings.HasPrefix(hostport, "[")
}

// page serves a file of the frontend, or index.html for a path that is none.
func page(frontend fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if isFile(frontend, name) {
			http.ServeFileFS(w, r, frontend, name)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			http.NotFound(w, r)
			return
		}
		if !isFile(frontend, "index.html") {
			http.Error(w, "The web page is not built. Run: just install", http.StatusServiceUnavailable)
			return
		}
		http.ServeFileFS(w, r, frontend, "index.html")
	}
}

func isFile(frontend fs.FS, name string) bool {
	info, err := fs.Stat(frontend, name)
	return err == nil && !info.IsDir()
}
