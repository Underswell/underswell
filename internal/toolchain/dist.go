package toolchain

import (
	"errors"
	"net/url"
	"slices"
)

// Dist is where the tools step fetches a build tool's distribution and its publisher checksum, and every host the
// fetch may reach, redirects included.
type Dist struct {
	Tool, Version, URL, SumURL, Alg string
	Hosts                           []string
}

// archives are, per tool, the distribution archives the tools step fetches; the first is the default.
var archives = map[string][]string{"maven": {"bin.tar.gz", "bin.zip"}, "gradle": {"bin.zip", "all.zip"}}

// Distribution gives the distribution of a released Maven or Gradle version, in the wrapper's archive kind (Archive;
// empty for the default) so that a distributionSha256Sum names the same bytes. Gradle's services.gradle.org redirects
// to github.com and release-assets.githubusercontent.com and its checksum to downloads.gradle.org: those hosts serve
// this one fetch only, whose bytes are checked.
func Distribution(tool, version, archive string) (Dist, error) {
	if archive == "" && archives[tool] != nil {
		archive = archives[tool][0]
	}
	if !toolForm.MatchString(version) || !slices.Contains(archives[tool], archive) {
		return Dist{}, errors.New("toolchain: no distribution of " + tool + " " + version + " " + archive)
	}
	if tool == "maven" {
		u := "https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/" + version + "/apache-maven-" + version + "-" + archive
		return Dist{tool, version, u, u + ".sha512", "sha512", []string{"repo.maven.apache.org"}}, nil
	}
	u := "https://services.gradle.org/distributions/gradle-" + version + "-" + archive
	return Dist{tool, version, u, u + ".sha256", "sha256", []string{"services.gradle.org", "downloads.gradle.org", "github.com", "release-assets.githubusercontent.com"}}, nil
}

// Allows reports whether the fetch may reach a URL, the first or a redirect's: https without user information, on
// port 443, to a host of the distribution.
func (d Dist) Allows(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" || !slices.Contains(d.Hosts, u.Hostname()) {
		return errors.New("the " + d.Tool + " " + d.Version + " fetch may not reach that URL")
	}
	return nil
}

// Archive is the wrapper's archive kind of tool, empty when no wrapper declares one.
func Archive(tool string, ds []Declared) string {
	for _, d := range ds {
		if d.Ecosystem == "jvm" && d.What == tool+"-archive" {
			return d.Value
		}
	}
	return ""
}
