package console

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/authweb"
)

//go:embed templates/*.html
var templateFiles embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{"stamp": stamp, "pretty": pretty, "htmxConfig": htmxConfig, "deref": deref, "outcome": api.Outcome, "isText": isText, "base64": base64Of, "text": func(b []byte) string { return string(b) }, "formOf": formOf}).ParseFS(templateFiles, "templates/*.html"))

// page is what an authenticated page shows around its content: who is signed in and the session's
// CSRF token, which htmx sends as a header.
type page struct {
	Username, Headers string
	Task              api.TaskView
	Run               api.RunView
}

func newPage(p auth.Principal) page {
	return page{Username: p.Username, Headers: fmt.Sprintf(`{%q:%q}`, authweb.CSRFHeader, p.CSRF)}
}

func (h *handler) render(w http.ResponseWriter, status int, name string, data any) {
	var b strings.Builder
	if err := pages.ExecuteTemplate(&b, name, data); err != nil {
		h.internal(w, "render "+name, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(b.String()))
}

// message answers a form with a short fixed text, shown in the page's message element.
func (h *handler) message(w http.ResponseWriter, status int, text string) {
	h.render(w, status, "message", text)
}

// internal logs the failure and shows a fixed text: no detail reaches the page.
func (h *handler) internal(w http.ResponseWriter, what string, err error) {
	h.log.Error("console internal error", "what", what, "error", err.Error())
	authweb.Lost(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte("<p>Internal error.</p>\n"))
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// htmxConfig is htmx's configuration: no eval, no script tags, no injected indicator styles (the
// CSP allows no inline style), requests to this origin only, and no history cache. A 4xx answer of
// a form is swapped into the page so the person sees why it was refused; a 5xx is not.
func htmxConfig() string {
	return `{"allowEval":false,"allowScriptTags":false,"includeIndicatorStyles":false,"selfRequestsOnly":true,"historyCacheSize":0,` +
		`"responseHandling":[{"code":"204","swap":false},{"code":"[23]..","swap":true},{"code":"4..","swap":true},{"code":"5..","swap":false,"error":true}]}`
}

// pretty indents a JSON payload for display; anything else is shown as it is. html/template
// escapes the result.
func pretty(payload json.RawMessage) string {
	var b bytes.Buffer
	if err := json.Indent(&b, payload, "", "  "); err != nil {
		return string(payload)
	}
	return b.String()
}

// deref shows a boolean the run view holds by pointer (a verdict's agreement); the template calls it
// only when the pointer is set.
func deref(b *bool) bool { return *b }
