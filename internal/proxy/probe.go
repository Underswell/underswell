package proxy

import (
	"fmt"
	"net"
	"strings"
)

// Probe dials each entry of allow, in order, with dial, and reports which entries
// were reached. ok is true when at least one entry was reached.
func Probe(allow []string, dial func(network, address string) (net.Conn, error)) (report string, ok bool) {
	lines := make([]string, 0, len(allow))
	for _, entry := range allow {
		conn, err := dial("tcp", entry)
		if err != nil {
			lines = append(lines, fmt.Sprintf("cannot reach %s: %v", entry, err))
			continue
		}
		_ = conn.Close()
		lines = append(lines, "reached "+entry)
		ok = true
	}
	return strings.Join(lines, "; "), ok
}
