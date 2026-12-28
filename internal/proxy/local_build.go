package proxy

import (
	"errors"
	"net/netip"
)

// ifaceInfo is an interface as the proxy sees it: its name, whether it is up, and its addresses with their prefixes.
type ifaceInfo struct {
	Name     string
	Up       bool
	Prefixes []netip.Prefix
}

// buildLocal gives the prefixes to deny from the interfaces and the texts of the route tables (r6 nil: no IPv6 table): the
// whole of the completeness rules, apart from reading the host. Interfaces and routes must agree both ways: every route is
// on a listed interface (loopback apart), every network a route attaches is denied whole, an attached default is
// indeterminate, and every address of an up interface lies in an attached route of its own, and a route chosen by its source is refused.
func buildLocal(infos []ifaceInfo, r4 string, r6 *string) ([]netip.Prefix, error) {
	t4, err := routes4(r4)
	if err != nil {
		return nil, err
	}
	var t6 routeTable
	if r6 != nil {
		if t6, err = routes6(*r6); err != nil {
			return nil, err
		}
		if err = noSubtree(t6); err != nil {
			return nil, err
		}
	}
	listed := map[string]bool{}
	var out []netip.Prefix
	found := false
	for _, in := range infos {
		listed[in.Name] = true
		for _, p := range in.Prefixes {
			found = true
			out = append(out, p.Masked(), netip.PrefixFrom(p.Addr(), p.Addr().BitLen()))
			if p.Addr().IsLoopback() {
				continue
			}
			t := t4
			if p.Addr().Is6() {
				if r6 == nil {
					return nil, errors.New("proxy: " + in.Name + " has an IPv6 address and there is no IPv6 route table")
				}
				t = t6
			}
			if in.Up && !attached(t, in.Name, p.Addr()) {
				return nil, errors.New("proxy: " + in.Name + " has the address " + p.Addr().String() + " and no route that attaches it")
			}
		}
	}
	if !found {
		return nil, errors.New("proxy: the host has no interface address")
	}
	for _, r := range append(append(routeTable{}, t4...), t6...) {
		if g := r.Gateway; g.IsValid() {
			out = append(out, netip.PrefixFrom(g, g.BitLen()))
		}
		if r.Iface == "lo" {
			continue
		}
		switch {
		case !listed[r.Iface]:
			return nil, errors.New("proxy: the route table names " + r.Iface + ", which the interface list does not show")
		case r.Gateway.IsValid():
		case r.Dst.Bits() == 0:
			return nil, errors.New("proxy: " + r.Iface + " has a route to every address and no next hop")
		default:
			out = append(out, r.Dst)
		}
	}
	return out, nil
}
