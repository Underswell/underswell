package prep

import (
	"crypto/x509"
	"os"
)

// readProbeFile reads a file the client rendered; a variable, so that a check can fail it.
var readProbeFile = os.ReadFile

// systemRoots is the pool of a request with no CA of its own; a variable, so that a check can tell it from the request's CA.
var systemRoots = x509.SystemCertPool

// probeRoots is the pool of the TLS client: the request's CA when it has one, the system's pool when it has none. A CA
// that is expected and cannot be read, or holds no certificate, is the class tls: the probe never falls back to the
// system pool, which would verify a destination the owner did not name.
func probeRoots(q ProbeRequest, caFile string) (*x509.CertPool, string) {
	if q.CA == "" {
		pool, err := systemRoots()
		if err != nil {
			return nil, "tls"
		}
		return pool, ""
	}
	ca, err := readProbeFile(caFile)
	pool := x509.NewCertPool()
	if err != nil || len(ca) == 0 || !pool.AppendCertsFromPEM(ca) {
		return nil, "tls"
	}
	return pool, ""
}

// probeAuthorization is the header value the request's credential asks for, read back from its file. A credential that
// is expected and whose file cannot be read, is empty or holds anything but the exact header is the class other: the
// probe never goes on without it, which would class an anonymous answer as the credential's.
func probeAuthorization(q ProbeRequest, authFile string) (string, string) {
	want := probeHeader(q)
	if want == "" {
		return "", ""
	}
	got, err := readProbeFile(authFile)
	if err != nil || string(got) != want {
		return "", "other"
	}
	return want, ""
}
