package runner

import "net/netip"

// notPublic4 are the IPv4 blocks of the IANA special-purpose registry that are not globally reachable, and
// every block above 223.255.255.255 (multicast, reserved and the broadcast address); the IETF protocol
// assignments block 192.0.0.0/24 is refused whole.
var notPublic4 = prefixes("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
	"224.0.0.0/3")

// public6 is the global unicast block of IPv6 (2000::/3); notPublic6 are the registry blocks inside it that are not
// globally reachable (the IETF protocol assignments block 2001::/23 is refused whole). Everything outside public6
// is refused: unique local, link-local, multicast, loopback, unspecified, the well-known NAT64 prefix 64:ff9b::/96
// and the reserved space. A NAT64 or DNS64 prefix a network chooses for itself inside 2000::/3 cannot be told from
// a global address by the address alone and is NOT detected.
var (
	public6    = netip.MustParsePrefix("2000::/3")
	notPublic6 = prefixes("2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
)

func prefixes(texts ...string) (out []netip.Prefix) {
	for _, t := range texts {
		out = append(out, netip.MustParsePrefix(t))
	}
	return out
}

func inBlocks(a netip.Addr, blocks []netip.Prefix) bool {
	for _, b := range blocks {
		if b.Contains(a) {
			return true
		}
	}
	return false
}

// publicAddresses reports whether the answer for the DNS control name is at least one address and every address
// is globally reachable: IPv4 outside notPublic4, IPv6 inside public6 and outside notPublic6; an IPv4-mapped IPv6
// address is judged as its IPv4 address and an address with a zone is refused. Text that is no address is refused.
func publicAddresses(addrs []string) bool {
	for _, text := range addrs {
		a, err := netip.ParseAddr(text)
		if err != nil || a.Zone() != "" {
			return false
		}
		if a = a.Unmap(); a.Is4() && inBlocks(a, notPublic4) || a.Is6() && (!public6.Contains(a) || inBlocks(a, notPublic6)) {
			return false
		}
	}
	return len(addrs) > 0
}
