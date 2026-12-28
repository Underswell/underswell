package proxy

import "net/netip"

// special is one entry of the pinned table of the destinations that neither an exception nor the public rule may reach.
type special struct{ Prefix, Name string }

// specialUse is the IANA IPv4 and IPv6 special-purpose address registries (checked 2026-12-18) plus the multicast
// ranges and the metadata address of AWS, entry by entry; the checks of this package pin its size and check every
// entry. Deliberately NOT in it: the three RFC 1918 private ranges and unique-local fc00::/7, which are what the
// private exception is for (the public rule refuses them by itself), and IPv4-mapped ::ffff:0:0/96, which the policy
// reads as its IPv4 address. The deprecated IPv4-compatible block ::/96 is denied whole.
var specialUse []special

// specialPrefixes are the table's prefixes.
func specialPrefixes() []netip.Prefix {
	out := make([]netip.Prefix, len(specialUse))
	for i, s := range specialUse {
		out[i] = netip.MustParsePrefix(s.Prefix)
	}
	return out
}
