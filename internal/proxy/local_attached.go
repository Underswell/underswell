package proxy

import (
	"errors"
	"net/netip"
)

// attached tells whether a route with no next hop on the interface holds the address.
func attached(t routeTable, iface string, a netip.Addr) bool {
	for _, r := range t {
		if r.Iface == iface && !r.Gateway.IsValid() && r.Dst.Contains(a) {
			return true
		}
	}
	return false
}

// noSubtree refuses a table with a route chosen by its source address (IPv6 subtree routing): that is not how Underswell
// prepares its namespace, and such a route is not a network the proxy can name.
func noSubtree(t routeTable) error {
	for _, r := range t {
		if r.Src.IsValid() {
			return errors.New("proxy: a route of " + r.Iface + " to " + r.Dst.String() + " is chosen by its source " + r.Src.String())
		}
	}
	return nil
}
