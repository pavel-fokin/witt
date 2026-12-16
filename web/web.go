// Package web embeds the built frontend.
package web

import (
	"embed"
	"io/fs"
)

// dist has only .gitkeep until the frontend is built, so that Go builds without
// Node.
//
//go:embed all:dist
var embedded embed.FS

// Dist is the contents of web/dist.
var Dist = func() fs.FS {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}()
