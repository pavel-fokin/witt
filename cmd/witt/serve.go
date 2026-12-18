package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	publicHost := os.Getenv("WITT_PUBLIC_HOST")
	login, err := server.NewLogin(publicHost, os.Getenv("WITT_LOGIN_USER"), os.Getenv("WITT_LOGIN_PASSWORD"), os.Getenv("WITT_API_TOKEN"), store)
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
	if login != nil {
		url = "https://" + publicHost
	}
	fmt.Println("witt is at", url)
	if !local && login == nil {
		fmt.Fprintln(os.Stderr, "witt: warning: anyone on the network can read and change the notes, there is no password")
	}

	srv := &http.Server{Handler: server.New(a, web.Dist, login), ReadHeaderTimeout: 10 * time.Second}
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

// where returns the address to open in a browser for a listener, and whether
// only this computer can reach it.
func where(addr *net.TCPAddr) (url string, local bool) {
	host := addr.IP.String()
	if addr.IP.IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, fmt.Sprint(addr.Port)), addr.IP.IsLoopback()
}
