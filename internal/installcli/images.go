package installcli

import (
	"fmt"
	"regexp"
	"strings"

	"underswell/internal/sandbox"
)

// Images are the images one build of the command uses, each as name@sha256:digest and never a tag
// (images by digest).
type Images struct {
	Net         string // the forwarder that owns the network namespace
	DB          string // PostgreSQL 16
	App         string // the application: server, uw-setup, uw-auth, git, the docker client
	Sandbox     string // the approved sandbox image
	Identity    string // an identity image named by hand; a release names none: a login builds it here
	Proxy       string // the egress proxy image of the codex runtime
	ProxyClaude string // the egress proxy image of the claude runtime
	Base        string // the base a login builds the identity images from
	Core        string // the shared layer a dynamic sandbox composes onto a base toolchain image (uw-core)
	DepsProxy   string // the proxy a dependency preparation reaches its package sources through (uw-proxy-deps)
	Profile     string // retired: a language profile never picks the image the server runs (profile_image.go)
	Port        string // the console's port on the host (port.go); empty: 7421
	Limits      string // the installation's limits (limits.go); empty: the server's defaults
	Quiet       bool   // no look for a new version (newer_record.go)
	Pins        string // the recorded overlay of the toolchain policy (toolpins_record.go), as a plain absolute path; empty: none
	Console     string // the console v2 bundle's build (console.go); empty: the embedded page and console v1
	ConsoleDir  string // the placed copy of that bundle, which the application mounts read-only

	Primary Connected   // the first runtime the logins connected (runtimes.go); empty when none
	Extras  []Connected // every runtime after the primary, in the order they serve
	// Providers names every provider with a usable session, separated by commas, for the console's page and
	// the application. SessionsRead says the login records were read, so an empty Providers is nobody.
	Providers    string
	SessionsRead bool
}

// unreleased is the digest of a build that no release has filled yet.
var unreleased = "sha256:" + strings.Repeat("0", 64)

// Release is this build's table. A release build sets released, which replaces every digest;
// until then Check refuses the table, so an unreleased build starts nothing.
var Release = Images{
	Net:         "ghcr.io/underswell/uw-net@" + unreleased,
	DB:          "docker.io/library/postgres@" + unreleased,
	App:         "ghcr.io/underswell/uw-app@" + unreleased,
	Sandbox:     "ghcr.io/underswell/uw-sandbox@" + unreleased,
	Proxy:       "ghcr.io/underswell/uw-proxy-codex@" + unreleased,
	ProxyClaude: "ghcr.io/underswell/uw-proxy-claude@" + unreleased,
	Base:        "ghcr.io/underswell/uw-identity-base@" + unreleased,
	Core:        "ghcr.io/underswell/uw-core@" + unreleased,
	DepsProxy:   "ghcr.io/underswell/uw-proxy-deps@" + unreleased,
}

// released is set by the release build at link time (scripts/release-install.sh): the nine
// images of the table in the order of this function, each name@sha256:digest, separated by
// spaces. It is empty in every other build, and anything but nine names changes nothing.
var released string

func init() {
	if m, ok := tableOf(released); ok {
		Release = m
	}
}

// tableOf reads the nine names a release build links in: the seven of the first releases, then
// the core image and the dependency proxy.
func tableOf(text string) (Images, bool) {
	f := strings.Fields(text)
	if len(f) != 9 {
		return Images{}, false
	}
	return Images{Net: f[0], DB: f[1], App: f[2], Sandbox: f[3], Proxy: f[4], ProxyClaude: f[5], Base: f[6], Core: f[7], DepsProxy: f[8]}, true
}

var imagePattern = regexp.MustCompile("^[a-z0-9][a-z0-9.:/-]*@sha256:[0-9a-f]{64}$")

// Check refuses a table with an image that is not name@sha256:digest or still has the
// unreleased digest.
func (m Images) Check() error {
	for _, e := range m.entries() {
		if !imagePattern.MatchString(e[1]) {
			return fmt.Errorf("the %s image %q is not name@sha256:digest", e[0], e[1])
		}
		if strings.HasSuffix(e[1], "@"+unreleased) {
			return fmt.Errorf("the %s image has no released digest: this build cannot install", e[0])
		}
		if e[0] == "core" && !sandbox.ImageByDigest(e[1]) {
			return fmt.Errorf("the core image %q is not named by digest alone (the server refuses a tag with a digest)", e[1])
		}
	}
	return nil
}

// entries is the table in its fixed order, each as role and image. An identity image is in it
// only when one was named by hand.
func (m Images) entries() [][2]string {
	list := [][2]string{{"net", m.Net}, {"db", m.DB}, {"app", m.App}, {"sandbox", m.Sandbox}}
	if m.Identity != "" {
		list = append(list, [2]string{"identity", m.Identity})
	}
	return append(list, [2]string{"proxy", m.Proxy}, [2]string{"claude proxy", m.ProxyClaude}, [2]string{"identity base", m.Base},
		[2]string{"core", m.Core}, [2]string{"deps proxy", m.DepsProxy})
}
