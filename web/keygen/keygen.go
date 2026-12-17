// Package kgweb holds the screens of the seller's key tool.
package kgweb

import (
	"embed"
	"io/fs"
)

//go:embed ui
var files embed.FS

// UI returns the key tool's screen files.
func UI() fs.FS {
	s, err := fs.Sub(files, "ui")
	if err != nil {
		panic(err)
	}
	return s
}
