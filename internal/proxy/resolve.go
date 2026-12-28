package proxy

import (
	"context"
	"net/netip"
	"strings"
)

// lookupNetIP is the system resolver; a variable, so that the name it is given can be seen.
var lookupNetIP = netLookup

// absolute is the name as an absolute DNS name, with its one trailing dot: the resolver then takes it exactly as it is,
// with no search domain added.
func absolute(host string) string { return strings.TrimSuffix(host, ".") + "." }

// LookupNetIP resolves host as an absolute name.
func (netResolver) LookupNetIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return lookupNetIP(ctx, absolute(host))
}
