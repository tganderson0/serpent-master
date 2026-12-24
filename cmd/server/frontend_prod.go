//go:build production

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var frontend embed.FS

func frontendFS() fs.FS {
	dist, err := fs.Sub(frontend, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}
