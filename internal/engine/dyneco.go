package engine

import "underswell/internal/product"

// ecosystem is the toolchain ecosystem that a product is for on this server (dynamic sandbox): java and kotlin build on
// the JVM, csharp on .NET, python on Python, as the profile names them; react and the angular products on node, which
// is routed with the flag on or off; and, only when --dynamic-go is on, go and rust as product.EcosystemOf says. With
// the flag off it is the profile's alone, exactly as before the flag existed, so a Go or a rust product keeps the fixed
// image of the server. The verifier takes the same answer from the checker it is given.
func (d *Dynamic) ecosystem(p product.Product) string {
	eco := product.EcosystemOf(p)
	switch {
	case (eco == "go" || eco == "rust") && (d == nil || !d.Go):
		return ""
	}
	return eco
}

// route is the ecosystem of the dynamic sandbox that p runs in on this server, or "" when p runs on the server's fixed
// image: every product of a server with no dynamic sandbox, and every product whose ecosystem this server does not
// route. A node product is routed whenever the dynamic sandbox is on.
func (d *Dynamic) route(p product.Product) string {
	if d == nil {
		return ""
	}
	return d.ecosystem(p)
}
