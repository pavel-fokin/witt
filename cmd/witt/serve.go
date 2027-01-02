package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/server"
	"github.com/pavel-fokin/witt/web"
)

// serve shows the notes in a browser until it is interrupted.
func serve(ctx context.Context, a *app.App, store *db.DB, args []string) error {
	flags := newFlags("serve")
	addr := flags.String("addr", "127.0.0.1:8080", "address to listen on")
	if _, err := parseArgs(flags, args, 0, 0); err != nil {
		return err
	}
	if err := applyEnvironment(ctx, a, store); err != nil {
		return err
	}
	if when := os.Getenv("WITT_RESTORED"); when != "" {
		if ended, err := store.Restored(ctx, when); err != nil {
			return err
		} else if ended {
			fmt.Fprintln(os.Stderr, "witt: WITT_RESTORED is new: no note is shared with anyone now")
		}
	}
	publicHost := os.Getenv("WITT_PUBLIC_HOST")
	config := server.Config{Mode: server.Local, Store: store}
	if publicHost != "" {
		config = server.Config{Mode: server.Hosted, Host: publicHost, Store: store}
	}
	handler, err := server.New(a, web.Dist, config)
	if err != nil {
		return err
	}
	// Before the address is printed, so that whoever reads it can stop the server.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url, local := where(listener.Addr().(*net.TCPAddr))
	if config.Mode == server.Hosted {
		url = "https://" + publicHost
	}
	fmt.Println("witt is at", url)
	if !local && config.Mode == server.Local {
		fmt.Fprintln(os.Stderr, "witt: warning: anyone on the network can create an account here, and the connection is not encrypted")
	}

	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

const minTokenLength = 32

// tokenChars matches an API token: printable ASCII without spaces, so that it
// fits in a header as it is.
var tokenChars = regexp.MustCompile(`^[\x21-\x7e]+$`)

// applyEnvironment gives the installation's user the credentials and the tokens
// of the environment: the credentials only while the user has no password, the
// tokens always, so that without one that of an earlier start no longer works.
func applyEnvironment(ctx context.Context, a *app.App, store *db.DB) error {
	username, password := os.Getenv("WITT_LOGIN_USER"), os.Getenv("WITT_LOGIN_PASSWORD")
	if (username == "") != (password == "") {
		return errors.New("WITT_LOGIN_USER and WITT_LOGIN_PASSWORD go together: set both or neither")
	}
	if username != "" {
		err := a.ApplyEnvCredentials(ctx, username, password)
		if errors.Is(err, app.ErrHasPassword) {
			fmt.Fprintln(os.Stderr, "witt: warning: WITT_LOGIN_USER and WITT_LOGIN_PASSWORD are no longer read: the account has a password")
		} else if err != nil {
			return fmt.Errorf("WITT_LOGIN_USER and WITT_LOGIN_PASSWORD: %w", err)
		}
	}
	user, err := a.User(ctx)
	if err != nil {
		return err
	}
	return applyTokens(ctx, user.ID, store)
}

// tokenVariables are the variables that hold the tokens, with what each is for.
var tokenVariables = []struct{ name, scope string }{
	{"WITT_API_TOKEN", db.ScopeAPI},
	{"WITT_SYNC_TOKEN", db.ScopeSync},
}

// applyTokens gives the user the tokens of the environment. A scope without a
// variable has none. The tokens that people made on the page stay as they are.
// Nothing changes if one of the environment cannot be a token.
func applyTokens(ctx context.Context, userID uuid.UUID, store *db.DB) error {
	for _, v := range tokenVariables {
		if token := os.Getenv(v.name); token != "" && (len(token) < minTokenLength || !tokenChars.MatchString(token)) {
			return fmt.Errorf("%s must be at least 32 characters, printable and without spaces", v.name)
		}
	}
	// One token for both would give a program with the API token the sync too.
	if token := os.Getenv("WITT_API_TOKEN"); token != "" && token == os.Getenv("WITT_SYNC_TOKEN") {
		return errors.New("WITT_API_TOKEN and WITT_SYNC_TOKEN must differ")
	}
	for _, v := range tokenVariables {
		var err error
		if token := os.Getenv(v.name); token == "" {
			err = store.DeleteTokens(ctx, userID, v.scope)
		} else {
			err = store.ReplaceTokens(ctx, userID, v.scope, db.HashToken(token), time.Now())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// where returns the address to open in a browser for a listener, and whether
// only this computer can reach it.
func where(addr *net.TCPAddr) (url string, local bool) {
	host := addr.IP.String()
	if addr.IP.IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, fmt.Sprint(addr.Port)), addr.IP.IsLoopback()
}
