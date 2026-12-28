package toolchain

import (
	"slices"
	"strings"
)

// Image is a toolchain base the policy gives: the ecosystem and version, the reference repository:tag, and the
// pinned digest, empty when the version is not pinned. The tag is resolved to a digest once; only the digest is used
// after.
type Image struct{ Ecosystem, Version, Ref, Pin string }

// Base is the base image of an ecosystem for a need of JDK, SDK or Python: exactly its version, or for an at-least
// need the lowest allowed version not below it; the zero Need takes the policy's default. A version the policy does
// not allow is refused, naming the declaration and the allowed versions.
func (p *Policy) Base(ecosystem string, n Need) (Image, error) {
	v := n.Version
	switch {
	case v == "":
		v = p.defaults[ecosystem]
	case !n.Exact:
		best := ""
		for _, a := range p.images[ecosystem].versions {
			if compareVersions(a, n.Version) >= 0 && (best == "" || compareVersions(a, best) < 0) {
				best = a
			}
		}
		if best != "" {
			v = best
		}
	}
	return p.ref(ecosystem, v, n)
}

// Runtime is the extra .NET runtime image of a major, for an older netN.0 target that must run.
func (p *Policy) Runtime(major string, from Declared) (Image, error) {
	return p.ref("dotnet-runtime", major, Need{"dotnet", "runtime", major, true, from})
}

func (p *Policy) ref(ecosystem, v string, n Need) (Image, error) {
	r := p.images[ecosystem]
	switch {
	case v == "":
		return Image{}, &Refusal{"the " + ecosystem + " toolchain", "(nothing declared)", 0, "the toolchain policy has no default " + ecosystem}
	case !slices.Contains(r.versions, v):
		return Image{}, &Refusal{"the " + n.What + " " + n.Version, n.From.File, n.From.Line, "the toolchain policy allows " + ecosystem + " " + strings.Join(r.versions, ", ")}
	}
	return Image{ecosystem, v, r.repo + ":" + strings.ReplaceAll(r.tag, "{v}", v), p.pins[[2]string{ecosystem, v}]}, nil
}

// Versions are an ecosystem's allowed versions as listed; Python's feed the Python need.
func (p *Policy) Versions(ecosystem string) []string {
	return slices.Clone(p.images[ecosystem].versions)
}

// Denied reports whether the owner denied a digest: checked after every tag resolution and at every attempt start.
func (p *Policy) Denied(digest string) bool { return slices.Contains(p.denies, digest) }
