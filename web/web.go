// Package web holds the screens (HTML, CSS, JS, fonts) built into the exe.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static returns the screen files rooted at the static folder.
func Static() fs.FS {
	s, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return s
}
