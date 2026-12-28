package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"underswell/internal/pkgsource"
	"underswell/internal/prep"
	"underswell/internal/sandbox"
)

// sourceProbe is the runner of a package source check: it asks prep.RunProbe for one probe container, uw-prep --probe
// on the deps proxy's internal network, and gives back the closed fields of its answer. The credential goes to the
// container on its standard input only. Whatever the container or Docker said is dropped here: an error says only
// that the probe could not run.
type sourceProbe struct {
	Docker            sandbox.Docker
	Image, ProxyImage string // the core image (uw-prep is in it) and the deps proxy's image
	Limits            sandbox.Limits
}

// Probe runs one probe of q's source with its credential.
func (p sourceProbe) Probe(ctx context.Context, q pkgsource.Probe) (pkgsource.Reply, error) {
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return pkgsource.Reply{}, errors.New("server: no random id for a probe")
	}
	res, err := prep.RunProbe(ctx, p.Docker, prep.ProbeRun{ID: "probe-" + hex.EncodeToString(id), Image: p.Image, ProxyImage: p.ProxyImage, Limits: p.Limits,
		Request: prep.ProbeRequest{URL: q.Source.URL, CA: q.Source.CA, Kind: q.Credential.Kind, User: q.Credential.Username, Secret: string(q.Credential.Secret)}})
	if err != nil {
		if cerr := ctx.Err(); cerr != nil { // the caller's bound ended: the checker tells that class from a failed run
			return pkgsource.Reply{}, cerr
		}
		return pkgsource.Reply{}, errors.New("server: the probe could not run")
	}
	return pkgsource.Reply{Reached: res.Reached, Status: res.Status, Class: res.Class}, nil
}
