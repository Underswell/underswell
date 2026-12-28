package toolchain

import (
	"slices"
	"strings"

	"underswell/internal/imagetrust"
)

// TrustPolicy is the trust of an image the publisher policy allows: the evidence carries it with no host.
const TrustPolicy = "policy"

// Trust is how an image was allowed: Level is TrustPolicy for a publisher repository, else the level of the live
// setting of Host, the image's registry host.
type Trust struct{ Level, Host string }

// NotTrusted is the refusal of an image outside the publisher policy whose registry host has no trust setting.
type NotTrusted struct{ Host string }

func (e *NotTrusted) Error() string {
	return "toolchain: the image host " + e.Host + " is not trusted: it is outside the publisher policy and has no trust setting"
}

// RegistryHost is the registry host of a reference: its first element when that names a registry (a dot or a port in
// it, or localhost), else Docker Hub's, as Docker reads a reference.
func RegistryHost(ref string) string {
	first, _, found := strings.Cut(ref, "/")
	if found && (strings.ContainsAny(first, ".:") || first == "localhost") {
		return first
	}
	return "docker.io"
}

// Consult says how img is allowed against the live settings (registry host to level), the setting of its host read
// first, publisher hosts included: insecure-transport on a host is recorded as such even for a publisher's image;
// otherwise a publisher repository is the policy's own, and any other image needs an untrusted-publisher setting on its
// host, else it is a *NotTrusted.
func Consult(img Image, settings map[string]string) (Trust, error) {
	repo := img.Ref
	if i := strings.LastIndex(repo, ":"); i >= 0 && !strings.Contains(repo[i:], "/") {
		repo = repo[:i]
	}
	host := RegistryHost(repo)
	level := settings[host]
	switch {
	case level == imagetrust.InsecureTransport:
		return Trust{Level: level, Host: host}, nil
	case slices.ContainsFunc(publishers, func(p string) bool { return strings.HasPrefix(repo, p) }):
		return Trust{Level: TrustPolicy}, nil
	case level == imagetrust.UntrustedPublisher:
		return Trust{Level: level, Host: host}, nil
	}
	return Trust{}, &NotTrusted{Host: host}
}
