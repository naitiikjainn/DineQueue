package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var assets embed.FS

func dashboard() http.Handler {
	root, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	return http.FileServerFS(root)
}
