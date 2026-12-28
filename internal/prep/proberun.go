package prep

import (
	"net/url"
	"strings"

	"underswell/internal/sandbox"
)

// ProbeRun is one probe of a package source in a container: the run's id (the preparation's form), the image that holds
// uw-prep (the core image), the deps proxy's image, the installation's limits and the request. The credential in the
// request reaches the container on its standard input only: no argument, environment, label or volume holds it.
type ProbeRun struct {
	ID, Image, ProxyImage string
	Limits                sandbox.Limits
	Request               ProbeRequest
}

// probeOutCap bounds what is kept of the probe container's output: the closed answer is under 100 bytes.
const probeOutCap = 4096

func (p ProbeRun) run() Run {
	return Run{ID: p.ID, Image: p.Image, ProxyImage: p.ProxyImage, Limits: p.Limits}
}

// destination is the one host:port the proxy is allowed, taken from the URL: no port is 443.
func (p ProbeRun) destination() (string, error) {
	u, err := url.Parse(p.Request.URL)
	if err != nil {
		return "", err
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return strings.ToLower(u.Hostname()) + ":" + port, nil
}

// probeArgs run uw-prep --probe as the preparation's user on the run's internal network, with the request on standard
// input: no cache, no inputs, no tools volume.
func (p ProbeRun) probeArgs() []string {
	r := p.run()
	a := append([]string{"run", "--rm", "--interactive", "--name=" + r.box()}, r.hardening("probe")...)
	return append(a, "--user="+PrepUser, "--network="+r.net(), "--entrypoint=/usr/local/bin/uw-prep", r.image(), "--probe")
}

// fillArgs put the allowlist volume's one file in place, offline, as root with no capability.
func (p ProbeRun) fillArgs() []string {
	r := p.run()
	a := append([]string{"run", "--rm", "--interactive", "--network=none"}, r.hardening("probe-setup")...)
	return append(a, "--user=0:0", mount(r.allow(), "/a", "", true), "--entrypoint=tar", r.image(), "-x", "--no-same-owner", "-C", "/a")
}
