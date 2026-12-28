package server

import (
	"log/slog"

	"underswell/internal/api"
	"underswell/internal/authweb"
	"underswell/internal/pkgsource"
	"underswell/internal/sandbox"
)

// The check of a package source in the server. The route is mounted when newServed is given a checker, and Run gives it
// one only when --core-image and --deps-proxy-image are given: without them the route does not exist (404) and nothing
// new is reachable. The checker is ONE value, built once by sourceChecker and shared by every request, so that one
// check runs at a time whatever the source.

// checkRoutes is the check route over checker; none without one.
func checkRoutes(checker api.SourceChecker, log *slog.Logger) []authweb.Route {
	if checker == nil || isNilPointer(checker) {
		return nil
	}
	return api.SourceCheckRoutes(checker, log)
}

// checkerConfigured reports whether o gives the probe images the checker needs, and so whether the check route is mounted.
func checkerConfigured(o Options) bool { return o.CoreImage != "" && o.DepsProxyImage != "" }

// sourceChecker is the shared checker over the store, the credential directory and a probe container of the images in
// o; nil when the options give none.
func sourceChecker(o Options, store pkgsource.SourceLister, dir string) api.SourceChecker {
	if !checkerConfigured(o) {
		return nil
	}
	lim := o.Limits
	if lim == (sandbox.Limits{}) {
		lim = sandbox.DefaultLimits()
	}
	return pkgsource.NewChecker(store, pkgsource.Dir{Path: dir}, sourceProbe{Docker: sandbox.CLI{}, Image: o.CoreImage, ProxyImage: o.DepsProxyImage, Limits: lim})
}
