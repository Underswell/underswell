package server

import (
	"net/http"

	"underswell/internal/api"
	"underswell/internal/authweb"
)

// A route of Table() is mounted by every server, or it is conditional: a server mounts it only when its options enable it.
// A walk of the table over a started server takes MountedTable, never Table, so each route is judged as that server serves it.

// conditionalRoute is a route of Table() and the condition under which a server mounts it.
type conditionalRoute struct {
	method, path string
	enabled      func(Options) bool
}

// conditionalRoutes lists every conditional route of Table(); a route added to checkRoutes is listed here too.
var conditionalRoutes = []conditionalRoute{
	{http.MethodPost, api.SourcesPath + "/{id}/check", checkerConfigured},
}

func conditionOf(r authweb.Route) (func(Options) bool, bool) {
	for _, c := range conditionalRoutes {
		if c.method == r.Method && c.path == r.Path {
			return c.enabled, true
		}
	}
	return nil, false
}

// Conditional reports whether r is a conditional route of Table().
func Conditional(r authweb.Route) bool {
	_, ok := conditionOf(r)
	return ok
}

// Mounted reports whether a server started with o mounts r: every route of the table but a conditional one o leaves out.
func Mounted(o Options, r authweb.Route) bool {
	enabled, ok := conditionOf(r)
	return !ok || enabled(o)
}

// MountedTable is Table() as a server started with o mounts it.
func MountedTable(o Options) []authweb.Route {
	var out []authweb.Route
	for _, r := range Table() {
		if Mounted(o, r) {
			out = append(out, r)
		}
	}
	return out
}
