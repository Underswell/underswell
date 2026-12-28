package proxy

import "io"

// LoadAllowlist reads the allowlist file of uw-proxy. Without exceptions it is ParseAllowlist's strict form, and a
// flag is an error; with them it is ParseExceptionAllowlist's (the deps proxy of a preparation).
func LoadAllowlist(r io.Reader, exceptions bool) ([]Entry, error) {
	if exceptions {
		return ParseExceptionAllowlist(r)
	}
	got, err := ParseAllowlist(r)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(got))
	for i, t := range got {
		out[i] = Entry{Target: t}
	}
	return out, nil
}

// Targets are the entries' targets, in order.
func Targets(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Target
	}
	return out
}
