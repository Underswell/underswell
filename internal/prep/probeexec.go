package prep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"underswell/internal/proxy"
	"underswell/internal/sandbox"
)

// RunProbe runs one probe: the allowlist of the one destination, the internal network with the deps proxy, and uw-prep
// --probe on it, within ctx. A destination the deps proxy cannot allow (a port but 443, an address literal) is the
// proxy's denial and runs nothing. Every object of the run is removed whatever happens, outside a context that ended;
// objects left are an error. The error names no output of the container.
func RunProbe(ctx context.Context, d sandbox.Docker, p ProbeRun) (res ProbeResult, err error) {
	r := p.run()
	if !runID.MatchString(p.ID) || p.Image == "" || p.ProxyImage == "" || p.Request.Check() != nil {
		return ProbeResult{}, errors.New("prep: the probe lacks a plain id, an image, a proxy image or a usable request")
	}
	host, err := p.destination()
	if err != nil {
		return ProbeResult{}, err
	}
	allow, err := proxy.DepsAllowlist([]string{host})
	if err != nil {
		return ProbeResult{Class: "proxy_denied"}, nil
	}
	tarball, err := singleFileTar("allowlist", 0o644, allow)
	if err != nil {
		return ProbeResult{}, err
	}
	defer func() {
		err = errors.Join(err, cleanup(ctx, d, p.ID)) // a cleanup that fails is reported with the first error, not instead of it
	}()
	steps := [][]string{{"volume", "create", r.label(), r.allow()}, p.fillArgs()}
	for i, a := range append(steps, r.netArgs()...) {
		var in io.Reader
		if i == 1 {
			in = bytes.NewReader(tarball)
		}
		if _, e := d.Run(ctx, in, a...); e != nil {
			return ProbeResult{}, errors.New("prep: docker " + strings.Join(a[:2], " ") + " failed for the probe")
		}
	}
	raw, err := json.Marshal(p.Request)
	if err != nil {
		return ProbeResult{}, err
	}
	c, err := d.RunCapped(ctx, bytes.NewReader(raw), probeOutCap, p.probeArgs()...)
	clear(raw)
	if err != nil || c.ExitCode != 0 || c.StdoutTotal > int64(len(c.Stdout)) {
		return ProbeResult{}, errors.New("prep: the probe container did not give an answer")
	}
	return DecodeProbeResult(c.Stdout)
}
