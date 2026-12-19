// Package local opens the notes of this computer.
package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/db"
)

// Home returns the folder of the notes: $WITT_HOME, or ~/.witt without it.
func Home() (string, error) {
	if home := os.Getenv("WITT_HOME"); home != "" {
		return home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".witt"), nil
}

// Open opens the notes in home. The revisions made through the App have the
// source. The caller closes the database.
func Open(ctx context.Context, home, source string) (*app.App, *db.DB, error) {
	store, err := db.Open(ctx, filepath.Join(home, "witt.db"))
	if err != nil {
		return nil, nil, err
	}
	a, err := app.New(ctx, store, source)
	if err != nil {
		return nil, nil, errors.Join(err, store.Close())
	}
	return a, store, nil
}
