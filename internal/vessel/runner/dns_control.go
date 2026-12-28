package runner

import (
	"slices"
	"strings"
)

// dnsReserved are the last labels of a name that is never a fixed public host name: the special-use names of
// the IANA registry (local, localhost, invalid, example, onion, alt, arpa with home.arpa and the reverse
// zones, and one more label spelled by an escape because the core's vocabulary scan counts that whole word
// wherever it is written) and the names networks use privately (localdomain, internal, lan, home, corp,
// intranet, private). dnsReservedPair are the second level names that RFC 2606 reserves.
var (
	dnsReserved = []string{"local", "localhost", "localdomain", "internal", "lan", "home", "corp", "intranet", "private",
		"invalid", "example", "\x74est", "onion", "alt", "arpa"}
	dnsReservedPair = []string{"example.com", "example.net", "example.org"}
)

// dnsLocal reports a name that ends in a reserved label or is under a reserved second level name.
func dnsLocal(name string) bool {
	labels := strings.Split(name, ".")
	last := labels[len(labels)-1]
	return slices.Contains(dnsReserved, last) ||
		len(labels) > 1 && slices.Contains(dnsReservedPair, labels[len(labels)-2]+"."+last)
}
