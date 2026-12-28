package prep

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// lineBreaks are the characters no credential field may hold: a header must stay one line.
const lineBreaks = nl + string(rune(13))

// Check refuses a request that is not one https URL with no user information, query or fragment, a proxy that is a
// host and a port, and a credential whose fields fit its kind. An error names no value.
func (q ProbeRequest) Check() error {
	u, err := url.Parse(q.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(q.URL) > 2048 {
		return errors.New("prep: the probe's URL is not a plain https URL")
	}
	if _, _, err := net.SplitHostPort(q.proxy()); err != nil || len(q.CA) > 65536 {
		return errors.New("prep: the probe's proxy or CA is not usable")
	}
	switch {
	case q.Kind == "none" && q.User == "" && q.Secret == "":
	case q.Kind == "token" && q.User == "" && len(q.Secret) >= 4 && len(q.Secret) <= 4096 && !strings.ContainsAny(q.Secret, lineBreaks):
	case q.Kind == "basic" && q.User != "" && !strings.ContainsAny(q.User, ":"+lineBreaks) && len(q.Secret) >= 4 && len(q.Secret) <= 4096 && !strings.ContainsAny(q.Secret, lineBreaks):
	default:
		return errors.New("prep: the probe's credential does not fit its kind")
	}
	return nil
}
