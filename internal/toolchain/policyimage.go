package toolchain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Policy is the owner's toolchain policy: per ecosystem the versions it allows and the publisher repository and tag of
// each; a default version; the default Maven and Gradle; pins (an ecosystem version to one digest), denied digests,
// and pinned mode, in which every allowed version is pinned.
type Policy struct {
	Revision string
	Pinned   bool
	Tools    map[string]string // maven and gradle: the default version
	images   map[string]imageRow
	defaults map[string]string
	pins     map[[2]string]string
	denies   []string
}

type imageRow struct {
	versions  []string
	repo, tag string
}

var (
	// publishers are the repositories the policy allows: Docker Official Images and Microsoft's .NET images.
	publishers  = []string{"docker.io/library/", "mcr.microsoft.com/dotnet/"}
	versionForm = map[string]*regexp.Regexp{"jvm": regexp.MustCompile("^[0-9]+$"), "dotnet": regexp.MustCompile("^[0-9]+$"),
		"dotnet-runtime": regexp.MustCompile("^[0-9]+$"), "python": regexp.MustCompile("^[0-9]+[.][0-9]+$"),
		"node": regexp.MustCompile("^[0-9]+$"), "rust": regexp.MustCompile("^[0-9]+[.][0-9]+$"), "go": regexp.MustCompile("^[0-9]+[.][0-9]+$")}
	// deniedTag are tag words the policy refuses: musl bases (busybox tar, other native packages), previews, Windows.
	deniedTag = []string{"alpine", "preview", "rc", "ea", "beta", "nightly", "nanoserver", "windowsservercore"}
)

// image reads an image row: an ecosystem's allowed versions, its publisher repository and its tag with {v}.
func (p *Policy) image(eco string, versions []string, repo, tag string) error {
	form := versionForm[eco]
	if form == nil || p.images[eco].repo != "" {
		return errors.New("the image row of " + eco + " is unknown or repeated")
	}
	for i, v := range versions {
		if !form.MatchString(v) || slices.Contains(versions[:i], v) {
			return errors.New("the " + eco + " version " + v + " is malformed or repeated")
		}
	}
	if !slices.ContainsFunc(publishers, func(s string) bool { return strings.HasPrefix(repo, s) }) {
		return errors.New("the repository " + repo + " is not of a publisher the policy allows")
	}
	words := strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '.' })
	if strings.Count(tag, "{v}") != 1 || slices.ContainsFunc(words, func(w string) bool { return slices.Contains(deniedTag, w) }) {
		return errors.New("the tag " + tag + " is not one {v} tag of a glibc release image")
	}
	if eco == "python" && !slices.Contains(words, "slim") {
		return errors.New("the python tag " + tag + " is not a slim image (the full image's /usr/bin/python3 is Debian's)")
	}
	p.images[eco] = imageRow{versions, repo, tag}
	return nil
}
