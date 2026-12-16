// Command witt keeps markdown notes for a person and their AI agents: one file
// per note, with every change committed to git.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/pflag"

	"github.com/pavel-fokin/witt/internal/notes"
)

const usage = `witt keeps markdown notes, one file per note, in git.

Usage:
  witt create [slug] [-m reason] [--tags a,b] < content   make a note, print its id
  witt read <id>                                          print the note's file
  witt update <id> [-m reason] [--tags a,b] < content     replace the content
  witt rename <id> <slug> [-m reason]                     change the slug in the file name
  witt search [--tags a,b] [query]                        list id, title and tags
  witt help                                               print this text

The notes are in $WITT_HOME/notes. WITT_HOME is ~/.witt by default.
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
	home, err := wittHome()
	if err != nil {
		return err
	}
	store := notes.NewStore(home)

	command, args := args[0], args[1:]
	switch command {
	case "create":
		return create(store, args)
	case "read":
		return read(store, args)
	case "update":
		return update(store, args)
	case "rename":
		return rename(store, args)
	case "search":
		return search(store, args)
	case "help", "-h", "--help":
		return help(args)
	default:
		return fmt.Errorf("unknown command %q, see witt help", command)
	}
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
