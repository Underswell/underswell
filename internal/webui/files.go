// Package webui holds the compiled console's public files.
package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"time"
)

//go:embed dist
var assets embed.FS

var assetTypes = map[string]string{
	".js":          "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".woff2":       "font/woff2",
	".woff":        "font/woff",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".ico":         "image/x-icon",
	".webmanifest": "application/manifest+json",
}

var angularHash = regexp.MustCompile("-[A-Z0-9]{8}[.][a-z0-9]+$")

// ServeFile serves a single file of the console at /app/: the bundle's in use, else the embedded one. The caller
// supplies the exact name under dist or under the bundle's directory.
func ServeFile(w http.ResponseWriter, r *http.Request, name string) {
	if b := inUse.Load(); b != nil {
		serveFrom(w, r, name, b.read)
		return
	}
	serveFile(w, r, assets, name)
}

func serveFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	serveFrom(w, r, name, func(name string) ([]byte, error) { return fs.ReadFile(files, "dist/"+name) })
}

// read is the bytes of the bundle's file name as Load read them.
func (b *Bundle) read(name string) ([]byte, error) {
	if data, ok := b.files[name]; ok {
		return data, nil
	}
	return nil, fs.ErrNotExist
}

func serveFrom(w http.ResponseWriter, r *http.Request, name string, read func(string) ([]byte, error)) {
	if name == "." || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	contentType := assetTypes[path.Ext(name)]
	if name == "index.html" {
		contentType = "text/html; charset=utf-8"
	}
	if contentType == "" {
		http.NotFound(w, r)
		return
	}
	data, err := read(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	cache := "no-cache"
	if angularHash.MatchString(path.Base(name)) {
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
