// Command witt keeps markdown notes for a person and their AI agents, with every
// change recorded as a revision.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/local"
	"github.com/pavel-fokin/witt/internal/remote"
)

// syncTimeout limits the whole sync of one command. It is a variable so that
// the tests, which run witt as a subprocess, can shorten it.
var syncTimeout = 2 * time.Second

// syncWhen is when a command syncs with the remote: before it runs, so it
// works on fresh notes, or after it has saved and printed.
type syncWhen int

const (
	syncBefore syncWhen = iota
	syncAfter
)

const usage = `witt keeps markdown notes and every revision of them.

Usage:
  witt create [-m reason] < content                       make a note, print its id
  witt read <id> [--rev n]                                print the note, or an old revision
  witt history <id>                                       list revision, time and reason
  witt write <id> [-m reason] < content                   replace the content
  witt patch <id> [-m reason] < edits.json                change parts of the content
  witt search [--tags a,b] [--archived] [query]           list id, title and tags
  witt export <file.zip>                                  save all notes and their history to a new file
  witt import <file.zip>                                  add the notes of an exported file
  witt serve [--addr host:port]                           open the notes in a browser, at 127.0.0.1:8080 by default
  witt help                                               print this text

` + core.EditsHint + `

A #word in a note is a tag, and search --tags finds the notes that have it.
Notes that the person has archived are left out of a search without a query and
come last with one. search --archived lists only them.
The notes are in $WITT_HOME/witt.db. WITT_HOME is ~/.witt by default.
If $WITT_HOME/remote names a server (url, sync token), every command except help
and serve syncs the notes with it, and a failed sync only prints a warning.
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
		return withApp(create, syncAfter, args)
	case "read":
		return withApp(read, syncBefore, args)
	case "history":
		return withApp(history, syncBefore, args)
	case "write":
		return withApp(write, syncAfter, args)
	case "patch":
		return withApp(patch, syncAfter, args)
	case "search":
		return withApp(search, syncBefore, args)
	case "export":
		return withApp(exportNotes, syncBefore, args)
	case "import":
		return withApp(importNotes, syncAfter, args)
	case "serve":
		return withSource(core.SourceWeb, serve, args)
	case "help", "-h", "--help":
		return help(args)
	default:
		return fmt.Errorf("unknown command %q, see witt help", command)
	}
}

// withApp runs a command of the CLI that needs the notes, and syncs them with
// the remote when there is one. A write that failed is not synced.
func withApp(command func(context.Context, *app.App, []string) error, when syncWhen, args []string) error {
	return withSource(core.SourceCLI, func(ctx context.Context, a *app.App, _ *db.DB, args []string) error {
		a = a.WithActor(cliActor())
		client := remoteClient()
		if client != nil && when == syncBefore {
			syncNotes(ctx, a, client)
		}
		if err := command(ctx, a, args); err != nil {
			return err
		}
		if client != nil && when == syncAfter {
			syncNotes(ctx, a, client)
		}
		return nil
	}, args)
}

// cliActor returns the author of what this command changes: the agent that runs
// it, as far as it makes itself known in the environment. It is what the
// environment says, not a proof: an agent that another agent starts can come out
// as the other.
func cliActor() core.Actor {
	// Claude Code sets a value such as claude-code_2-1-357_agent.
	name, _, _ := strings.Cut(os.Getenv("AI_AGENT"), "_")
	claude := core.Actor{Type: core.ActorAgent, ID: strings.ToLower(name)}
	switch {
	case claude.ID != "" && claude.Valid():
		return claude
	case os.Getenv("CODEX_THREAD_ID") != "":
		return core.Actor{Type: core.ActorAgent, ID: "codex"}
	case os.Getenv("ANTIGRAVITY_AGENT") != "":
		return core.Actor{Type: core.ActorAgent, ID: "antigravity"}
	}
	return core.Actor{Type: core.ActorUnknown}
}

// remoteClient returns the client of the remote in $WITT_HOME, or nil if
// there is none or its file cannot be used. That is a warning, not an error:
// the command still does its work.
func remoteClient() *remote.Client {
	home, err := local.Home()
	if err != nil {
		return nil
	}
	r, err := remote.Load(home)
	if err != nil {
		warn(err)
		return nil
	}
	if r == nil {
		return nil
	}
	return remote.NewClient(*r, nil)
}

// syncNotes syncs within syncTimeout. Whatever goes wrong is a warning, so
// the output and the exit status of the command stay its own.
func syncNotes(ctx context.Context, a *app.App, c *remote.Client) {
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	warnings, err := remote.Sync(ctx, a, c)
	for _, w := range warnings {
		warn(w)
	}
	if err != nil {
		warn(err)
	}
}

func warn(text any) {
	fmt.Fprintf(os.Stderr, "witt: warning: %v\n", text)
}

// withSource runs a command that needs the notes. The revisions it makes have
// the source.
func withSource(source string, command func(context.Context, *app.App, *db.DB, []string) error, args []string) error {
	home, err := local.Home()
	if err != nil {
		return err
	}
	ctx := context.Background()
	a, store, err := local.Open(ctx, home, source)
	if err != nil {
		return err
	}
	return errors.Join(command(ctx, a, store, args), store.Close())
}
