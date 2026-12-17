// Command witt keeps markdown notes for a person and their AI agents, with every
// change recorded as a revision.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/pflag"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

const usage = `witt keeps markdown notes and every revision of them.

Usage:
  witt create [slug] [-m reason] < content                make a note, print its id
  witt read <id> [--rev n]                                print the note, or an old revision
  witt history <id>                                       list revision, time and reason
  witt update <id> [-m reason] < content                  replace the content
  witt rename <id> <slug> [-m reason]                     change the slug
  witt search [--tags a,b] [query]                        list id, title and tags
  witt serve [--addr host:port]                           open the notes in a browser, at 127.0.0.1:8080 by default
  witt help                                               print this text

A #word in a note is a tag, and search --tags finds the notes that have it.
The notes are in $WITT_HOME/witt.db. WITT_HOME is ~/.witt by default.
`

func main() {
	err := run(os.Args[1:])
	if errors.Is(err, pflag.ErrHelp) {
		fmt.Print(usage)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "witt:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("no command\n\n" + usage)
	}
	command, args := args[0], args[1:]
	switch command {
	case "create":
		return withApp(create, args)
	case "read":
		return withApp(read, args)
	case "history":
		return withApp(history, args)
	case "update":
		return withApp(update, args)
	case "rename":
		return withApp(rename, args)
	case "search":
		return withApp(search, args)
	case "serve":
		return withSource(core.SourceWeb, serve, args)
	case "help", "-h", "--help":
		return help(args)
	default:
		return fmt.Errorf("unknown command %q, see witt help", command)
	}
}

// withApp runs a command of the CLI that needs the notes.
func withApp(command func(context.Context, *app.App, []string) error, args []string) error {
	return withSource(core.SourceCLI, func(ctx context.Context, a *app.App, _ *db.DB, args []string) error {
		return command(ctx, a, args)
	}, args)
}

// withSource runs a command that needs the notes. The revisions it makes have
// the source.
func withSource(source string, command func(context.Context, *app.App, *db.DB, []string) error, args []string) error {
	home, err := wittHome()
	if err != nil {
		return err
	}
	ctx := context.Background()
	store, err := db.Open(ctx, filepath.Join(home, "witt.db"))
	if err != nil {
		return err
	}
	a, err := app.New(ctx, store, source)
	if err == nil {
		err = command(ctx, a, store, args)
	}
	return errors.Join(err, store.Close())
}

func wittHome() (string, error) {
	if home := os.Getenv("WITT_HOME"); home != "" {
		return home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".witt"), nil
}
