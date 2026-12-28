package pkgsource

import "slices"

// failClasses are the closed set of reasons an index was not reached.
var failClasses = []string{"dns", "refused", "timeout", "tls", "proxy_denied", "other"}

// classify gives the answer's fields from a runner's reply and whether the source has a credential. A reply that
// names no HTTP answer, or a status outside 100 to 599, is not a reached index; a class outside the closed set is
// other. 407 is the proxy's own refusal. 2xx: the request was accepted (ok with a credential, none without); that
// proves the credential only when the index refuses anonymous requests, which the check cannot know (recorded limit).
// 3xx proves nothing (the runner follows no redirect; a redirect to a login page is no acceptance): unknown.
// 401 and 403: denied. Any other status: reached, authentication unknown.
func classify(r Reply, hasCredential bool) (reachable bool, auth, class string, status int) {
	switch {
	case !r.Reached || r.Status < 100 || r.Status > 599:
		return false, "unknown", failClass(r.Class), 0
	case r.Status == 407:
		return false, "unknown", "proxy_denied", 0
	case r.Status == 401 || r.Status == 403:
		return true, "denied", "", r.Status
	case r.Status < 300 && r.Status >= 200 && hasCredential:
		return true, "ok", "", r.Status
	case r.Status < 300 && r.Status >= 200:
		return true, "none", "", r.Status
	}
	return true, "unknown", "", r.Status
}

func failClass(c string) string {
	if slices.Contains(failClasses, c) {
		return c
	}
	return "other"
}
