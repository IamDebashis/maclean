// Package web holds the compiled React frontend.
package web

import (
	"embed"
	"io/fs"
)

// The all: prefix keeps the package compiling on a fresh checkout, where
// dist contains nothing but .gitkeep.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend, rooted at the directory of index.html.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // Unreachable: "dist" is a valid, embedded path.
	}
	return sub
}
