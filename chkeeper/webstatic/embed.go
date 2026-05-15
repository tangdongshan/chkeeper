package webstatic

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var Dist embed.FS

// FS returns a filesystem rooted at web/dist
func FS() (fs.FS, error) {
	return fs.Sub(Dist, "web/dist")
}
