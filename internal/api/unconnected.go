package api

import "slices"

// unconnected is why a provider takes no new use: it has no sign-in. "" for one that has, or when the
// server is not told who has one.
func (h *handler) unconnected(runtime string) string {
	if h.signedIn == nil || slices.Contains(h.signedIn, runtime) {
		return ""
	}
	return runtime + " is not connected: in a terminal: underswell login " + runtime
}
