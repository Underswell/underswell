package prep

import (
	"errors"
	"strings"
)

// PipFrom is the pip recipe with the company sources of kind pypi rendered (design 5.4): the index URL of a mirror
// as PIP_INDEX_URL, an additional one as PIP_EXTRA_INDEX_URL, never with user information; the credentials in a
// netrc file under /tmp/uw/ that requests reads through NETRC; the CA bundle as PIP_CERT. One mirror at most, and
// a CA bundle only on the one company source of the preparation (see caOf).
func PipFrom(hashed bool, src []Source) (Rendered, error) {
	ss, err := forKind(src, "pypi")
	if err != nil {
		return Rendered{}, err
	}
	r := Pip(hashed)
	if len(ss) == 0 {
		return Rendered{Recipe: r}, nil
	}
	if _, err := caOf("pip", ss); err != nil {
		return Rendered{}, err
	}
	var extra, netrc string
	index := ""
	for _, s := range ss {
		switch {
		case s.Mode == "scoped":
			return Rendered{}, errors.New("prep: the source " + s.Name + " has the mode scoped, which pip does not have")
		case s.Mode == "mirror" && index != "":
			return Rendered{}, errors.New("prep: pip takes one mirror, not two")
		case s.Mode == "mirror":
			index = s.URL
		default:
			extra += " " + s.URL
		}
		if s.Secret != "" {
			netrc += pipNetrc(s)
		}
	}
	if index != "" {
		r.Env = append(r.Env, "PIP_INDEX_URL="+index)
	}
	if extra != "" {
		r.Env = append(r.Env, "PIP_EXTRA_INDEX_URL="+extra[1:])
	}
	if netrc != "" {
		r.Files = append(r.Files, BundleFile{"/tmp/uw/netrc", netrc})
		r.Env = append(r.Env, "NETRC=/tmp/uw/netrc")
	}
	if r, err = withCA(r, "pip", "PIP_CERT", ss); err != nil {
		return Rendered{}, err
	}
	r.Hosts = withHosts(r.Hosts, ss)
	secrets, pairs := secretsOf(ss)
	return Rendered{Recipe: r, Secrets: secrets, Pairs: pairs}, nil
}

// pipNetrc is one machine line of a .netrc for a credentialed source.
func pipNetrc(s Source) string {
	login := s.User
	if login == "" {
		login = "uw-token"
	}
	return "machine " + strings.Split(s.Host(), ":")[0] + " login " + login + " password " + s.Secret + nl
}
