package newer

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const latest = "https://github.com/Underswell/underswell/releases/latest"

// looker holds what the last look found. A look sends no body, no cookie and nothing that names
// this installation, and follows no redirect.
type looker struct {
	url, running, get string
	client            *http.Client
	log               *slog.Logger
	found             atomic.Pointer[map[string]string]
}

func newLooker(url, running, get string, log *slog.Logger) *looker {
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: stay}
	return &looker{url: url, running: running, get: get, log: log, client: client}
}

// look asks once. Any failure leaves nothing found and one quiet line.
func (l *looker) look(ctx context.Context) {
	location, status := "", 0
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, l.url, nil)
	if err == nil {
		req.Header.Set("User-Agent", "") // the client then sends none
		var res *http.Response
		if res, err = l.client.Do(req); err == nil {
			_ = res.Body.Close()
			if status = res.StatusCode; status/100 == 3 {
				location = res.Header.Get("Location")
			}
		}
	}
	if !strings.HasPrefix(location, tags) {
		l.log.Info("the look for a new version got no release", "status", status, "err", err)
	}
	found := notice(l.running, location, l.get)
	l.found.Store(&found)
}
