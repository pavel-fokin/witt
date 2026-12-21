// Package server is the HTTP layer. It serves the JSON API and the web page.
package server

import (
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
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

// New returns a handler that serves the API under /api and the files of
// frontend. A path that is not a file gets index.html, so that routes of the
// page work.
//
// By default the handler only allows local names and IP addresses. With login
// configured, it serves the configured public host and requires a session, or
// for the API the token. Revisions made with the token have the source api.
func New(a *app.App, frontend fs.FS, login *Login) http.Handler {
	r := chi.NewRouter()
	notes, pages := api(a, false), http.Handler(page(frontend))
	var publicHost string
	if login != nil {
		publicHost = login.host
		r.Use(hostedHeaders)
		r.Get("/login", login.show)
		r.Post("/login", login.signIn)
		notes = login.protectAPI(api(a, true), api(a.WithSource(core.SourceAPI), false))
		pages = login.protect(pages)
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
	return checkHost(protection.Handler(r), publicHost)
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
