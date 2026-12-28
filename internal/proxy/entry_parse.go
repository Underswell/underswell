package proxy

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// ParseExceptionAllowlist reads an allowlist whose lines may carry the flags private and literal after the target,
// once each, in either order. A target is what ParseAllowlist takes (a trailing dot is dropped: one canonical form), or an IP
// literal with the flag literal (and only then). Two lines of one target with different flags, anything else wrong, and a
// file with no entry are errors.
func ParseExceptionAllowlist(r io.Reader) ([]Entry, error) {
	var out []Entry
	seen := map[string]Entry{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e, err := parseEntry(line)
		if err != nil {
			return nil, fmt.Errorf("allowlist line %d: %w", n, err)
		}
		if was, ok := seen[e.Target]; ok && was != e {
			return nil, fmt.Errorf("allowlist line %d: %s has two flag forms", n, e.Target)
		}
		seen[e.Target] = e
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("the allowlist has no entry")
	}
	return out, nil
}

func parseEntry(line string) (e Entry, err error) {
	f := strings.Fields(line)
	for _, w := range f[1:] {
		switch {
		case w == "private" && !e.Private:
			e.Private = true
		case w == "literal" && !e.Literal:
			e.Literal = true
		default:
			return e, fmt.Errorf("%q is not a flag of an entry, or is repeated", w)
		}
	}
	host, port, err := net.SplitHostPort(f[0])
	if err != nil || host == "" || strings.ContainsAny(f[0], "*/") {
		return e, fmt.Errorf("%q is not an exact host:port", f[0])
	}
	if strings.HasSuffix(strings.TrimSuffix(host, "."), ".") || strings.Contains(host, "..") {
		return e, fmt.Errorf("%q is not a valid host name: empty label", f[0])
	}
	if e.Private && port != privatePort {
		return e, fmt.Errorf("%q: the flag private is for port %s only", f[0], privatePort)
	}
	a, perr := netip.ParseAddr(host)
	if (perr == nil) != e.Literal {
		return e, fmt.Errorf("%q: an IP literal needs the flag literal, and the flag needs an IP literal", f[0])
	}
	if perr != nil {
		got, err := ParseAllowlist(strings.NewReader(f[0]))
		if err != nil {
			return e, err
		}
		h, p, ok := normalize(got[0])
		if !ok {
			return e, fmt.Errorf("%q is not an exact host:port", f[0])
		}
		e.Target = net.JoinHostPort(h, p)
		return e, nil
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 || a.Zone() != "" {
		return e, fmt.Errorf("%q has a bad port or a zone", f[0])
	}
	e.Target = net.JoinHostPort(a.String(), port)
	return e, nil
}
