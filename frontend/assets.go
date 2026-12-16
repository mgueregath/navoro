package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// AssetsFS returns the embedded Vite build rooted at dist.
func AssetsFS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}
