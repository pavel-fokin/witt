// Package server is the HTTP layer. It serves the JSON API and the web page.
package server

import (
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
)

// New returns a handler that serves the API under /api and the files of
// frontend. A path that is not a file gets index.html, so that routes of the
// page work.
//
// There is no password, so the handler refuses what a web page of another site
// could send: requests for a foreign host, and writes from a foreign origin.
func New(a *app.App, frontend fs.FS) http.Handler {
	r := chi.NewRouter()
	r.Mount("/api", api(a))
	r.Get("/*", page(frontend))

	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forbidden(w, "Requests from other sites are not allowed.")
	}))
	return checkHost(protection.Handler(r))
}

// checkHost refuses a request unless its Host is localhost or an IP address.
// Otherwise a page of another site could be made to reach this server through a
// name that it controls, and that points at 127.0.0.1 (DNS rebinding), and so
// read and change the notes.
func checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHost(r.Host) {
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
