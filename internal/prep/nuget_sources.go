package prep

import (
	"errors"
	"html"
)

// NuGetFrom is the NuGet recipe with the company sources of kind nuget rendered into NuGet.Config (design 5.4): clear,
// then nuget.org (unless a mirror replaces it) and each source, its credential as a cleartext password inside the
// file under /tmp/uw/ only (a token goes as the password of the user uw-token), and packageSourceMapping when a
// source is scoped. The project's own nuget.config is not read by this recipe: the file is passed by --configfile.
func NuGetFrom(root string, locked bool, src []Source) (Rendered, error) {
	ss, err := forKind(src, "nuget")
	if err != nil {
		return Rendered{}, err
	}
	r := NuGet(root, locked)
	if len(ss) == 0 {
		return Rendered{Recipe: r}, nil
	}
	if _, err := caOf("NuGet", ss); err != nil {
		return Rendered{}, err
	}
	mirror, scoped := false, false
	var srcs, creds, maps string
	for _, s := range ss {
		mirror, scoped = mirror || s.Mode == "mirror", scoped || s.Mode == "scoped"
		if s.Mode == "scoped" && len(s.Patterns) == 0 {
			return Rendered{}, errors.New("prep: the scoped source " + s.Name + " names no package pattern")
		}
		n := html.EscapeString(s.Name)
		srcs += "<add key='" + n + "' value='" + html.EscapeString(s.URL) + "' />"
		if s.Secret != "" {
			user := s.User
			if user == "" {
				user = "uw-token"
			}
			creds += "<" + s.Name + "><add key='Username' value='" + html.EscapeString(user) + "' />" +
				"<add key='ClearTextPassword' value='" + html.EscapeString(s.Secret) + "' /></" + s.Name + ">"
		}
		if s.Mode == "scoped" {
			maps += "<packageSource key='" + n + "'>"
			for _, p := range s.Patterns {
				maps += "<package pattern='" + html.EscapeString(p) + "' />"
			}
			maps += "</packageSource>"
		}
	}
	pub := "<add key='nuget.org' value='https://api.nuget.org/v3/index.json' />"
	if mirror {
		pub = ""
	}
	body := "<configuration><packageSources><clear />" + pub + srcs + "</packageSources>"
	if creds != "" {
		body += "<packageSourceCredentials>" + creds + "</packageSourceCredentials>"
	}
	if scoped && pub != "" {
		maps += "<packageSource key='nuget.org'><package pattern='*' /></packageSource>"
	}
	if maps != "" {
		body += "<packageSourceMapping>" + maps + "</packageSourceMapping>"
	}
	r.Files[0].Content = body + "</configuration>" + nl
	r.Hosts = withHosts(r.Hosts, ss)
	if r, err = withCA(r, "NuGet", "SSL_CERT_FILE", ss); err != nil {
		return Rendered{}, err
	}
	secrets, pairs := secretsOf(ss)
	return Rendered{Recipe: r, Secrets: secrets, Pairs: pairs}, nil
}
