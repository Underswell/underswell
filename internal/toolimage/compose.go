package toolimage

import (
	"context"
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/toolchain"
)

// Request is one composition: the policy's base image and extra .NET runtime images, the approved core Id, the
// owner's denied digests, and what the project declares (global.json's SDK is checked against the image's).
type Request struct {
	Base     toolchain.Image
	Runtimes []toolchain.Image
	CoreID   string
	Denied   func(string) bool
	Declared []toolchain.Declared
}

// Composed is a composition's outcome: its Spec, the composed Id and the probe's lines.
type Composed struct {
	Spec       Spec
	ComposedID string
	Probe      map[string]string
	// Composition is the digest of the composition input (Composition): what the preparation key names, whatever Id a build gets.
	Composition string
}

// Compose pulls the base and the runtimes, builds the composed image and probes it.
func Compose(ctx context.Context, d Docker, q Request) (Composed, error) {
	s := Spec{Ecosystem: q.Base.Ecosystem, CoreID: q.CoreID}
	var majors []string
	for i, img := range append([]toolchain.Image{q.Base}, q.Runtimes...) {
		l, err := Pull(ctx, d, img, q.Denied)
		if err != nil {
			return Composed{}, err
		}
		if i == 0 {
			s.Base = l
		} else {
			s.Runtimes, majors = append(s.Runtimes, l), append(majors, img.Version)
		}
	}
	id, err := Build(ctx, d, s)
	if err != nil {
		return Composed{}, err
	}
	p, err := Probe(ctx, d, id, s.Ecosystem, q.Base.Version, majors)
	if err == nil && s.Ecosystem == "dotnet" {
		err = CheckSDK(q.Declared, p["dotnet"])
	}
	if err == nil && s.Ecosystem == "go" {
		err = CheckGo(q.Declared, p["obtained"])
	}
	if err != nil {
		return Composed{}, err
	}
	df, err := Dockerfile(s)
	if err != nil {
		return Composed{}, err
	}
	return Composed{s, id, p, Composition(s, df)}, nil
}

// Resolution is the toolchain-resolution entry (pkg-dyn-ev) of a composition of q. What resolution found before
// composing comes in r: build tool and version, policy revision, requested version, notices, pinned mode. Declarations
// are written "what value (file:line)"; the trust is policy (slice 1).
func (c Composed) Resolution(q Request, r evidence.ToolchainResolution) evidence.ToolchainResolution {
	r.Ecosystem, r.Obtained, r.BaseRef, r.BaseDigest = c.Spec.Ecosystem, c.Probe["obtained"], q.Base.Ref, c.Spec.Base.Digest
	r.CoreID, r.ComposedID, r.Probe, r.Trust, r.TrustHost = c.Spec.CoreID, c.ComposedID, c.Probe, "policy", ""
	r.ExtraRuntimes, r.Declared = []string{}, []string{}
	for _, l := range c.Spec.Runtimes {
		r.ExtraRuntimes = append(r.ExtraRuntimes, l.Digest)
	}
	for _, d := range q.Declared {
		r.Declared = append(r.Declared, fmt.Sprintf("%s %s (%s:%d)", d.What, d.Value, d.File, d.Line))
	}
	if r.Notices == nil {
		r.Notices = []string{}
	}
	return r
}
