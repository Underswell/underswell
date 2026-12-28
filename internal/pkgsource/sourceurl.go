package pkgsource

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// maxURLBytes is the longest URL a package source may have.
const maxURLBytes = 2048

// checkURL checks the URL of a package source: https only, printable ASCII
// without a space, no user information, query or fragment, a non-empty
// lowercase host (an IP address only when ipLiteral is true) and a port, when
// given, from 1 to 65535. Its errors begin with "url:" and never hold any part
// of raw.
func checkURL(raw string, ipLiteral bool) error {
	if len(raw) > maxURLBytes {
		return errors.New("url: length exceeds limit")
	}
	// Only the printable ASCII bytes '!' to '~' are allowed; this refuses
	// spaces, control bytes, DEL and non-ASCII bytes.
	for i := 0; i < len(raw); i++ {
		if raw[i] < '!' || raw[i] > '~' {
			return errors.New("url: invalid character")
		}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("url: invalid syntax")
	}
	if u.Scheme != "https" {
		return errors.New("url: invalid scheme")
	}
	if u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "#") {
		return errors.New("url: forbidden component")
	}

	host := u.Hostname()
	if host == "" || host != strings.ToLower(host) {
		return errors.New("url: invalid host")
	}
	// A bracketed host must be an IPv6 address; an unbracketed host must not
	// hold a colon.
	addr, addrErr := netip.ParseAddr(host)
	if strings.HasPrefix(u.Host, "[") {
		if !addr.Is6() {
			return errors.New("url: invalid host")
		}
	} else if strings.Contains(host, ":") {
		return errors.New("url: invalid host")
	}
	if addrErr == nil && !ipLiteral {
		return errors.New("url: address literals are disabled")
	}

	if strings.HasSuffix(u.Host, ":") {
		return errors.New("url: missing port number")
	}
	if port := u.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return errors.New("url: port out of range")
		}
	}
	return nil
}
