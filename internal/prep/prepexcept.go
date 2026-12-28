package prep

import (
	"errors"
	"strconv"
	"strings"

	"underswell/internal/proxy"
)

// exceptionArgs are the deps proxy's flags beyond the plain ones: --exceptions for allowlist entries that carry
// exceptions (a source with the private-address or the IP literal exception), given only when a host of the recipe has
// flags; --deny-addrs with the installation host's addresses, when the run has them. A preparation with neither runs
// the proxy exactly as before.
func (r Run) exceptionArgs() []string {
	var out []string
	for _, h := range r.Recipe.Hosts {
		if strings.Contains(h, " ") {
			out = append(out, "--exceptions")
			break
		}
	}
	if len(r.DenyAddrs) > 0 {
		out = append(out, "--deny-addrs", strings.Join(r.DenyAddrs, ","))
	}
	return out
}

// checkDeny refuses a host address of the run that is empty, is not one IP address or carries a zone: an exclusion that is
// dropped or never reaches the proxy is refused before anything starts.
func (r Run) checkDeny() error {
	for _, a := range r.DenyAddrs {
		if _, err := proxy.ParseAddrs(a); err != nil || strings.Contains(a, ",") {
			return errors.New("prep: the host address " + strconv.Quote(a) + " of the run " + r.ID + " is not one IP address")
		}
	}
	return nil
}
