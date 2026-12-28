package runner

import (
	"errors"
	"regexp"
)

// The two job domain observations.
const (
	jobDomainAbsent = "job domain absent"
	jobDomainNoRead = "no non-creating read"
)

var (
	digestRE  = regexp.MustCompile("^[0-9a-f]{64}$")
	dnsNameRE = regexp.MustCompile("^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.])+[a-z]{2,63}$")
)

// hostRecordSet reports whether any field of the macOS host record is set.
func (c Config) hostRecordSet() bool {
	return c.OverrideSHA256 != "" || c.OverrideUnavailable != "" || c.JobDomain != "" || c.DNSControlName != ""
}

// checkHostRecord refuses a host record that is partly set or not well formed: the override database is
// pinned by its digest or recorded as not available with a reason, never both and never neither.
func (c Config) checkHostRecord() error {
	if !c.hostRecordSet() {
		return nil
	}
	switch {
	case (c.OverrideSHA256 == "") == (c.OverrideUnavailable == ""):
		return errors.New("runner: the host record names exactly one of OverrideSHA256 and OverrideUnavailable")
	case c.OverrideSHA256 != "" && !digestRE.MatchString(c.OverrideSHA256):
		return errors.New("runner: OverrideSHA256 is not 64 lower-case hex digits")
	case c.OverrideUnavailable != "" && !shortLine(c.OverrideUnavailable):
		return errors.New("runner: OverrideUnavailable is not one short line")
	case c.JobDomain != jobDomainAbsent && c.JobDomain != jobDomainNoRead:
		return errors.New("runner: JobDomain is neither \"" + jobDomainAbsent + "\" nor \"" + jobDomainNoRead + "\"")
	case len(c.DNSControlName) > 253 || !dnsNameRE.MatchString(c.DNSControlName) || dnsLocal(c.DNSControlName):
		return errors.New("runner: DNSControlName is not a fixed public host name")
	}
	return nil
}
