// Package webui embeds the compiled React application (frontend/ → dist/).
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the web root.
func FS() fs.FS {
	f, _ := fs.Sub(dist, "dist")
	return f
}
