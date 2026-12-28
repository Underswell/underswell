package proxy

// Entry is one line of a deps proxy's allowlist (design rev2 table 9). Target is the canonical host:port: lower case,
// no trailing dot, the port always given (the proxy resolves the name as absolute). The two flags are exceptions for
// that one target only: Private lets the addresses the host resolves to be private (RFC 1918 and unique local, never
// loopback or link-local); Literal lets the host be an IP literal, which the proxy then dials as it is.
type Entry struct {
	Target  string
	Private bool
	Literal bool
}

// String is the entry's canonical line: the target, then literal, then private.
func (e Entry) String() string {
	s := e.Target
	if e.Literal {
		s += " literal"
	}
	if e.Private {
		s += " private"
	}
	return s
}
