package prep

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// userinfo is the user information of a URL: scheme://user:password@.
var userinfo = regexp.MustCompile("([A-Za-z][A-Za-z0-9+.-]*://)[^/@ " + string(rune(9)) + nl + "]+@")

// Redactor hides credentials in a preparation's output: uw-prep runs it before the output leaves the container, and
// the engine again before evidence is stored (design 5.5).
type Redactor struct{ forms [][]byte }

// NewRedactor takes the secret values and the user and password pairs of a preparation. Each value is hidden as
// written, in standard and URL base64, URL-encoded, and a pair also as the base64 of user:password (HTTP basic
// authentication). A value under 4 bytes is refused: hiding it would hide ordinary text.
func NewRedactor(secrets []string, pairs [][2]string) (*Redactor, error) {
	var forms []string
	for _, p := range pairs {
		secrets = append(secrets, p[1])
		forms = append(forms, base64.StdEncoding.EncodeToString([]byte(p[0]+":"+p[1])))
	}
	for _, s := range secrets {
		if len(s) < 4 {
			return nil, errors.New("prep: a secret value under 4 bytes cannot be redacted")
		}
		for _, e := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
			forms = append(forms, e.EncodeToString([]byte(s)))
		}
		forms = append(forms, s, url.QueryEscape(s), url.PathEscape(s))
	}
	// The longest first, so that a value inside a longer one does not leave the longer one's rest; equal ones adjacent.
	slices.SortFunc(forms, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	r := &Redactor{}
	for _, f := range slices.Compact(forms) {
		r.forms = append(r.forms, []byte(f))
	}
	return r, nil
}

// Redact gives b with every form of every value, and the user information of every URL, replaced by ***.
func (r *Redactor) Redact(b []byte) []byte {
	for _, f := range r.forms {
		b = bytes.ReplaceAll(b, f, []byte("***"))
	}
	return userinfo.ReplaceAll(b, []byte("${1}***@"))
}

// Leaks reports whether b holds a form of a value: the engine stores no output that does.
func (r *Redactor) Leaks(b []byte) bool {
	return slices.ContainsFunc(r.forms, func(f []byte) bool { return bytes.Contains(b, f) })
}
