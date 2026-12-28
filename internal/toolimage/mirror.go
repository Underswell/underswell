package toolimage

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Mirror is the company's image mirror for a pull: the registry that serves the policy's images in place of their
// public registries, and the credential the engine's own docker pull sends it. URL is the source's https URL (its path
// is the mirror's prefix); User with Secret is a basic credential, Secret alone a token, neither none. The pull's
// private directory is made on a verified tmpfs and nowhere else; no caller names a place.
type Mirror struct {
	URL, User string
	Secret    []byte
	place     *pullPlace
}

func (m Mirror) where() pullPlace {
	if m.place != nil {
		return *m.place
	}
	return realPlace()
}

var (
	userForm   = regexp.MustCompile("^[!-9;-~]{1,256}$")
	prefixForm = regexp.MustCompile("^[a-z0-9][a-z0-9._-]*$")
)

// target checks the mirror's URL and names where a policy repository is pulled from: the mirror's host and prefix, then
// the repository without its registry (Docker Hub's library/ kept). Its errors are fixed texts.
func (m Mirror) target(repo string) (host, from string, err error) {
	u, e := url.Parse(m.URL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || strings.Contains(u.Hostname(), ":") || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.Contains(m.URL, "%") || strings.Contains(u.Path, "//") {
		return "", "", errors.New("toolimage: the image mirror has no plain https URL")
	}
	hp := strings.ToLower(u.Hostname())
	if u.Port() != "" {
		hp += ":" + u.Port()
	}
	if strings.ToLower(u.Host) != hp || !registryHost(strings.ToLower(u.Hostname()), u.Port()) {
		return "", "", errors.New("toolimage: the image mirror's host is not a registry name Docker reads as one")
	}
	prefix := strings.Trim(u.Path, "/")
	segs := []string{hp}
	if prefix != "" {
		segs = append(segs, strings.Split(prefix, "/")...)
	}
	for _, s := range segs[1:] {
		if !prefixForm.MatchString(s) {
			return "", "", errors.New("toolimage: the image mirror's path is not a plain prefix")
		}
	}
	rest := repo
	if i := strings.Index(rest, "/"); i > 0 && (strings.ContainsAny(rest[:i], ".:") || rest[:i] == "localhost") {
		rest = rest[i+1:]
	}
	if !strings.Contains(rest, "/") {
		rest = "library/" + rest
	}
	if !repoForm.MatchString(rest) {
		return "", "", errors.New("toolimage: the repository " + repo + " has no plain name for the image mirror")
	}
	return segs[0], strings.Join(append(segs, rest), "/"), nil
}
