package proxy

import (
	"errors"
	"net/netip"
	"strings"
)

// ParseAddrs reads the addresses given to uw-proxy at start (--deny-addrs): a comma separated list of IP addresses, no zone.
// An empty list is an error: the switch is given when there are addresses, and an empty one would exclude nothing.
func ParseAddrs(list string) ([]netip.Addr, error) {
	if list == "" {
		return nil, errors.New("proxy: the list of addresses is empty")
	}
	var out []netip.Addr
	for _, s := range strings.Split(list, ",") {
		a, err := netip.ParseAddr(s)
		if err != nil || a.Zone() != "" {
			return nil, errors.New("proxy: " + s + " is not an IP address without a zone")
		}
		out = append(out, a)
	}
	return out, nil
}

// CheckMode refuses the probe of uw-proxy together with the exceptions or the start addresses: the probe dials without
// the request policy, so neither would take effect.
func CheckMode(probe, exceptions, deny bool) error {
	if probe && (exceptions || deny) {
		return errors.New("--probe cannot be used with --exceptions or --deny-addrs: the probe dials without the destination policy")
	}
	return nil
}
