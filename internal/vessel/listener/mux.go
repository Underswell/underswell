package listener

import (
	"net/http"
	"strings"
	"time"

	"underswell/internal/vessel/runnertoken"
	"underswell/internal/vessel/wire"
)

type handle func(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, body []byte)

// Route is one runner route: its method, its pattern and its body limit.
type Route struct {
	Method, Pattern string
	BodyLimit       int64
	handle          handle
}

// Routes is the route table of protocol 1.
func Routes() []Route { return (&listener{}).routes() }

func (l *listener) routes() []Route {
	p := wire.PathPrefix
	return []Route{
		{http.MethodPost, p + "hello", 64 << 10, l.hello},
		{http.MethodPost, p + "claim", 4 << 10, l.claim},
		{http.MethodGet, p + "executions/{id}/inputs/{name}", 0, l.input},
		{http.MethodPost, p + "executions/{id}/heartbeat", 4 << 10, l.heartbeat},
		{http.MethodPost, p + "executions/{id}/result", 24 << 20, l.result},
	}
}

// New is the listener's handler: the Host allow-list, then the route (404 for any other path or
// method), then the runner bearer (401), then the body within its limit (413).
func New(c Config) (http.Handler, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if c.Poll <= 0 {
		c.Poll = time.Second
	}
	l := &listener{c}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { refuse(w, http.StatusNotFound, "not found") })
	for _, rt := range l.routes() {
		mux.HandleFunc(rt.Pattern, l.guard(rt))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != c.Host {
			refuse(w, http.StatusForbidden, "host not allowed")
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func (l *listener) guard(rt Route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != rt.Method {
			refuse(w, http.StatusNotFound, "not found")
			return
		}
		if id, name := r.PathValue("id"), r.PathValue("name"); (id != "" && !wire.IsUUID(id)) || (name != "" && !wire.IsName(name)) {
			refuse(w, http.StatusNotFound, "not found")
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		run, err := l.Tokens.Check(r.Context(), token)
		if !ok || err != nil {
			refuse(w, http.StatusUnauthorized, "a runner token is required")
			return
		}
		l.Contacts.note(run.RunnerID, rt.Pattern)
		body, ok := readBody(w, r, rt.BodyLimit)
		if ok {
			rt.handle(w, r, run, body)
		}
	}
}
