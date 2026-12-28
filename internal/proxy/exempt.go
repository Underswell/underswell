package proxy

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// exceptions are the per-target exceptions of a deps proxy: the targets whose addresses may be private, and the
// targets that may be IP literals. Every other target keeps the default rules. dialer, when set, stands for the
// network; nil is the real one.
type exceptions struct {
	private, literal map[string]bool
	policy           func() (func(netip.Addr) bool, error) // the destination-denial policy as it stands now, nil with a custom AddrOK
	dialer           func(ctx context.Context, network, address string) (net.Conn, error)
}

// add records the flags of one entry; the proxy's allow map holds the target itself.
func (x *exceptions) add(e Entry) (target string, ok bool) {
	h, port, ok := normalize(e.Target)
	if !ok {
		return "", false
	}
	target = net.JoinHostPort(h, port)
	if x.private == nil {
		x.private, x.literal = map[string]bool{}, map[string]bool{}
	}
	if _, was := x.private[target]; was {
		e.Private, e.Literal = e.Private && x.private[target], e.Literal && x.literal[target]
	}
	x.private[target], x.literal[target] = e.Private, e.Literal
	return target, true
}

// privateNet is an address of a private network: RFC 1918 or unique local. Loopback, link-local, unspecified and
// multicast addresses are never part of an exception.
func privateNet(a netip.Addr) bool { return a.Unmap().IsPrivate() }

// pick gives the addresses to dial for an allowed target, or the status and reason of the refusal: a literal is its
// own address (only when the target is flagged, the caller has checked), a name is resolved here, and an address
// is kept when ok accepts it or the target has the exception for private addresses.
func (x *exceptions) pick(ctx context.Context, res Resolver, ok func(netip.Addr) bool, host, target string) ([]netip.Addr, int, string) {
	var denied func(netip.Addr) bool
	if x.policy != nil {
		var err error
		if denied, err = x.policy(); err != nil {
			return nil, http.StatusServiceUnavailable, "policy-unavailable"
		}
	}
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		addrs = []netip.Addr{a}
	} else if addrs, err = res.LookupNetIP(ctx, host); err != nil || len(addrs) == 0 {
		return nil, http.StatusBadGateway, "resolve-failed"
	}
	var dial []netip.Addr
	for _, a := range addrs {
		if denied != nil && denied(a) {
			continue
		}
		if ok(a) || (x.private[target] && privateNet(a) && onlyPort(target)) {
			dial = append(dial, a)
		}
	}
	if len(dial) == 0 {
		return nil, http.StatusForbidden, "private-address"
	}
	return dial, 0, ""
}
