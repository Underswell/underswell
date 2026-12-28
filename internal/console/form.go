package console

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"unicode/utf8"

	"underswell/internal/authweb"
)

// formLimit is the body limit of the request's route, read from the route table: the same number
// the guard put on the body. A request served under no route of the table takes
// authweb.DefaultBodyLimit.
func formLimit(r *http.Request) int64 {
	for _, rt := range routeTable(nil) {
		if rt.Method+" "+rt.Path == r.Pattern {
			return rt.Limit()
		}
	}
	return authweb.DefaultBodyLimit
}

var errTooLarge = errors.New("console: form body too large")

// readForm reads a form-encoded body with exactly the named fields, each once. It refuses a query string, a
// body over its route's limit (formLimit), invalid UTF-8, a malformed encoding, an unknown, repeated or
// missing field, and, for a form with no field, any body at all (51b).
func readForm(r *http.Request, fields ...string) (map[string]string, error) {
	return readFormWith(r, fields, nil)
}

// readFormWith is readForm with optional fields as well: each at most once, and absent from the
// result when not sent.
func readFormWith(r *http.Request, fields, optional []string) (map[string]string, error) {
	if r.URL.RawQuery != "" {
		return nil, errors.New("console: a form route takes no query")
	}
	limit := formLimit(r)
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge), int64(len(raw)) > limit:
		return nil, errTooLarge
	case err != nil:
		return nil, err
	case len(fields) == 0 && len(optional) == 0 && len(raw) != 0:
		return nil, errors.New("console: this form has no field")
	}
	values, err := url.ParseQuery(string(raw))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for name, v := range values {
		switch {
		case !slices.Contains(fields, name) && !slices.Contains(optional, name):
			return nil, fmt.Errorf("console: unknown field")
		case len(v) != 1:
			return nil, fmt.Errorf("console: repeated field")
		case !utf8.ValidString(v[0]):
			return nil, errors.New("console: a field is not valid UTF-8")
		}
		out[name] = v[0]
	}
	for _, name := range fields {
		if _, ok := out[name]; !ok {
			return nil, fmt.Errorf("console: missing field")
		}
	}
	return out, nil
}
