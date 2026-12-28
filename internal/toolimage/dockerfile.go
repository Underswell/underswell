// Package toolimage composes a dynamic-sandbox task's image: the policy's base with the core's binaries, static git
// and link tree copied in, no RUN step.
package toolimage

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

const (
	nl = string(rune(10))
	dq = string(rune(34))
)

var (
	digestForm = regexp.MustCompile("^sha256:[0-9a-f]{64}$")
	repoForm   = regexp.MustCompile("^[a-z0-9]+([._/-][a-z0-9]+)*$")
)

// short is the first 12 hex digits of a digest or Id; empty when it is not one.
func short(d string) string {
	if !digestForm.MatchString(d) {
		return ""
	}
	return d[7:19]
}

// CoreTag is the core's local tag, checked equal to the approved Id before each build (BuildKit resolves a digest
// reference to a local image against the registry).
func CoreTag(id string) string { return "uw-core:approved-" + short(id) }

// BaseTag is the local tag of a pulled base or runtime image, checked equal to the image its digest names.
func BaseTag(repo, digest string) string { return repo + ":uw-base-" + short(digest) }

// Local is a pulled image: its repository, the digest it was pulled by, and its Id.
type Local struct{ Repo, Digest, ID string }

// noLinks are the ecosystems whose toolchain is already where the sandbox's commands expect it (Node under
// /usr/local/bin, Go under /usr/local/go), so the core's link tree is not copied. Every other ecosystem copies its tree.
var noLinks = []string{"node", "go"}

// Spec is one composed image: the ecosystem (its link tree), the base, the approved core Id, .NET runtime images.
type Spec struct {
	Ecosystem string
	Base      Local
	CoreID    string
	Runtimes  []Local
}

// Dockerfile is the generated Dockerfile of s: the core's /usr/local/bin holds its nine static binaries and nothing else.
func Dockerfile(s Spec) (string, error) {
	df, _, err := dockerfileAndLayers(s)
	return df, err
}

// dockerfileAndLayers is the generated Dockerfile of s together with the most layers it adds to the base image.
func dockerfileAndLayers(s Spec) (string, int, error) {
	f, err := instructions(s)
	if err != nil {
		return "", 0, err
	}
	return strings.Join(f, nl) + nl, layerCount(f), nil
}

// instructions are the Dockerfile's instructions, one whole instruction per element (the build's layer check counts them).
func instructions(s Spec) ([]string, error) {
	ok := slices.Contains([]string{"jvm", "dotnet", "python", "node", "rust", "go"}, s.Ecosystem) && short(s.CoreID) != "" &&
		(s.Ecosystem == "dotnet" || len(s.Runtimes) == 0)
	for _, l := range append([]Local{s.Base}, s.Runtimes...) {
		ok = ok && repoForm.MatchString(l.Repo) && short(l.Digest) != ""
	}
	if !ok {
		return nil, errors.New("toolimage: an unknown ecosystem, a malformed repository or digest, or runtimes outside .NET")
	}
	from := "COPY --from=" + CoreTag(s.CoreID) + " "
	f := []string{"FROM " + BaseTag(s.Base.Repo, s.Base.Digest),
		from + "/usr/local/bin/ /usr/local/bin/",
		from + "/usr/bin/git /usr/bin/git", from + "/usr/libexec/git-core/ /usr/libexec/git-core/",
		from + "/usr/share/git-core/templates/ /usr/share/git-core/templates/"}
	if !slices.Contains(noLinks, s.Ecosystem) {
		f = append(f, from+"/opt/uw/links/"+s.Ecosystem+"/ /")
	}
	for _, r := range s.Runtimes {
		f = append(f, "COPY --from="+BaseTag(r.Repo, r.Digest)+" /usr/share/dotnet/shared/ /usr/share/dotnet/shared/")
	}
	// The module-seed start step copies /opt/uw/modseed: an empty directory made by WORKDIR (no RUN), root's because it is before USER.
	f = append(append(f, identityLines...), "WORKDIR /opt/uw/modseed", "USER 10002:10100", "WORKDIR /work")
	if s.Ecosystem == "python" {
		f = append(f, pylibLine)
	}
	if s.Ecosystem == "dotnet" {
		f = append(f, net4xLines()...)
	}
	f = append(f, "ENTRYPOINT ["+dq+"/usr/local/bin/uw-toolserver"+dq+"]")
	return f, nil
}
