package proxy

import (
	"net/netip"
	"sync"
)

// specialNets are the prefixes of the table, built on first use: the table is filled by the init functions of its files.
var specialNets = sync.OnceValue(specialPrefixes)

// denySet is the destination-denial policy of a proxy: the special-purpose blocks, the networks the proxy is attached to and the
// next hops of its routes (the prefixes of its own host), and the addresses given at start. It is checked before every
// exception and before the public rule.
type denySet struct {
	addrs map[netip.Addr]bool
	nets  []netip.Prefix
}

// newDeny gathers the addresses given at start and the prefixes of the proxy's own host into one policy.
func newDeny(addrs []netip.Addr, own []netip.Prefix) denySet {
	d := denySet{addrs: map[netip.Addr]bool{}, nets: own}
	for _, a := range addrs {
		d.addrs[a.Unmap().WithZone("")] = true
	}
	return d
}

// has reports whether a is denied: in a special-purpose block (an IPv4-mapped address as its IPv4), in a network or at an
// address of the proxy's own host, or one of the addresses given at start.
func (d denySet) has(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	for _, p := range specialNets() {
		if p.Contains(a) {
			return true
		}
	}
	for _, p := range d.nets {
		if p.Contains(a) {
			return true
		}
	}
	return d.addrs[a]
}
