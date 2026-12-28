package prep

// The probe of a package source: uw-prep in its probe mode reads one ProbeRequest on its standard input, which is the
// only place the credential goes, and prints one ProbeResult, whose fields are closed: a flag, a status and a class of
// a fixed set. It fetches the one URL it is given, through the deps proxy, over TLS it verifies, and follows no
// redirect.

// ProbeRequest is the standard input of uw-prep --probe. Proxy is host:port of the deps proxy ("" is proxy:3128).
type ProbeRequest struct {
	URL    string
	Proxy  string
	CA     string
	Kind   string // none, basic or token
	User   string
	Secret string
}

// ProbeResult is the standard output: Class is one of ProbeClasses when the index was not reached, empty when it was.
type ProbeResult struct {
	Reached bool
	Status  int
	Class   string
}

// ProbeClasses are the closed reasons an index was not reached.
var ProbeClasses = []string{"dns", "refused", "timeout", "tls", "proxy_denied", "other"}

// maxProbeRequest bounds the standard input: a URL, a CA bundle of at most 64 KiB and a value of at most 4 KiB.
const maxProbeRequest = 128 << 10

func (q ProbeRequest) proxy() string {
	if q.Proxy == "" {
		return "proxy:3128"
	}
	return q.Proxy
}
