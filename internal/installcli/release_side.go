package installcli

import (
	"fmt"
	"regexp"
)

// ReleaseSide is one installed release: its name, its command's SHA-256, the schema it runs on and
// its images in the order of the linked table: nine, or the first seven for a release installed
// before the core image.
type ReleaseSide struct {
	Version string   `json:"version"`
	Command string   `json:"command_sha256"`
	Schema  int      `json:"schema"`
	Images  []string `json:"images"`
}

var (
	versionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[a-z0-9.]+)?$`)
	sha256Pattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	idPattern      = regexp.MustCompile(`^v[0-9][a-z0-9.-]*-to-v[0-9][a-z0-9.-]*-[0-9]{8}T[0-9]{6}Z$`) // an upgrade's ID
)

// table is the images of a release, in the order the release build links them: the first seven,
// then the core image and the dependency proxy. A table that names neither is an old release's.
func (m Images) table() []string {
	list := []string{m.Net, m.DB, m.App, m.Sandbox, m.Proxy, m.ProxyClaude, m.Base}
	if m.Core == "" && m.DepsProxy == "" {
		return list
	}
	return append(list, m.Core, m.DepsProxy)
}

// Check refuses a side that does not name a release exactly.
func (s ReleaseSide) Check() error {
	if !versionPattern.MatchString(s.Version) || !sha256Pattern.MatchString(s.Command) || s.Schema < 1 || (len(s.Images) != 9 && len(s.Images) != 7) {
		return fmt.Errorf("the release %q is not a version, a command SHA-256, a schema and nine images (seven for an old release)", s.Version)
	}
	for _, image := range s.Images {
		if !imagePattern.MatchString(image) {
			return fmt.Errorf("the release %s image %q is not name@sha256:digest", s.Version, image)
		}
	}
	return nil
}
