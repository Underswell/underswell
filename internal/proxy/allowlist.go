package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// ParseAllowlist reads the allowlist file: one exact "host:port" per line, "#" comments
// and blank lines ignored. A wildcard, an IP literal, a missing or out-of-range port or
// anything after the entry is an error, and so is a file with no entry at all.
func ParseAllowlist(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		host, port, err := net.SplitHostPort(line)
		if err != nil || host == "" || strings.ContainsAny(line, " \t*/") {
			return nil, fmt.Errorf("allowlist line %d: %q is not an exact host:port", n, line)
		}
		if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
			return nil, fmt.Errorf("allowlist line %d: %q is an IP literal", n, line)
		}
		if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("allowlist line %d: %q has a bad port", n, line)
		}
		out = append(out, strings.ToLower(line))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("the allowlist has no entry")
	}
	return out, nil
}

// ParseLog reads the proxy's log back into decisions. The proxy's own startup line is
// skipped; any other line that is not a complete decision is an error, because evidence
// that cannot be read must not be silently dropped.
func ParseLog(r io.Reader) ([]Decision, error) {
	var out []Decision
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || bytes.HasPrefix(line, []byte("uw-proxy ")) {
			continue
		}
		var d Decision
		if err := json.Unmarshal(line, &d); err != nil {
			return nil, fmt.Errorf("proxy log line %d: %w", n, err)
		}
		if d.Target == "" || (d.Decision != "allow" && d.Decision != "deny") {
			return nil, fmt.Errorf("proxy log line %d: not a decision: %s", n, line)
		}
		out = append(out, d)
	}
	return out, sc.Err()
}
