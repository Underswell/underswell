package webui

import (
	"net/http"
	"strings"

	"underswell/internal/authweb"
)

// ServeApp is the PublicAsset handler for the approved console mount.
func ServeApp(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/app" && !strings.HasPrefix(r.URL.Path, "/app/") {
		http.NotFound(w, r)
		return
	}
	for name, value := range authweb.ConsoleHeaders() {
		w.Header().Set(name, value)
	}
	headers := w.Header()
	headers.Set("Cache-Control", "no-cache")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		headers.Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") || strings.Contains(r.URL.Path, "..") {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/app" {
		http.Redirect(w, r, "/app/", http.StatusMovedPermanently)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/app/")
	segments := strings.Split(name, "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, ".") || (segment == "" && i < len(segments)-1) {
			http.NotFound(w, r)
			return
		}
	}
	if !strings.Contains(lastSegment(name), ".") {
		name = "index.html"
	}
	ServeFile(w, r, name)
}

func lastSegment(name string) string {
	name = strings.TrimSuffix(name, "/")
	return name[strings.LastIndexByte(name, '/')+1:]
}
