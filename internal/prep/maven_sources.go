package prep

import (
	"errors"
	"html"
	"strings"
)

// MavenFrom is the Maven recipe with the company sources of kind maven rendered into settings.xml (design 5.4): a
// mirror becomes a mirror of everything, an additional source a repository and plugin repository of an active
// profile, and a credential a server entry (a token as an Authorization header). The settings file is the only place
// that holds the value; argv and environment are the recipe's own.
func MavenFrom(poms []string, src []Source) (Rendered, error) {
	ss, err := forKind(src, "maven")
	if err != nil {
		return Rendered{}, err
	}
	r := Maven(poms)
	if len(ss) == 0 {
		return Rendered{Recipe: r}, nil
	}
	if err := noCA("Maven", ss); err != nil {
		return Rendered{}, err
	}
	var mirrors, repos, plugins, servers string
	for _, s := range ss {
		id, u := html.EscapeString(s.Name), html.EscapeString(s.URL)
		switch s.Mode {
		case "mirror":
			if mirrors != "" {
				return Rendered{}, errors.New("prep: Maven takes one mirror, not two")
			}
			mirrors = "<mirrors><mirror><id>" + id + "</id><url>" + u + "</url><mirrorOf>*</mirrorOf></mirror></mirrors>"
		case "additional":
			repo := "<id>" + id + "</id><url>" + u + "</url>"
			repos += "<repository>" + repo + "</repository>"
			plugins += "<pluginRepository>" + repo + "</pluginRepository>"
		default:
			return Rendered{}, errors.New("prep: the source " + s.Name + " has the mode scoped, which Maven does not have")
		}
		servers += mavenServer(s)
	}
	body := "<settings>"
	if servers != "" {
		body += "<servers>" + servers + "</servers>"
	}
	body += mirrors
	if repos != "" {
		body += "<profiles><profile><id>uw-sources</id><repositories>" + repos + "</repositories>"
		body += "<pluginRepositories>" + plugins + "</pluginRepositories></profile></profiles>"
		body += "<activeProfiles><activeProfile>uw-sources</activeProfile></activeProfiles>"
	}
	body += strings.TrimPrefix(mavenSettings, "<settings>")
	r.Files[0].Content = body
	r.Hosts = withHosts(r.Hosts, ss)
	secrets, pairs := secretsOf(ss)
	return Rendered{Recipe: r, Secrets: secrets, Pairs: pairs}, nil
}

// mavenServer is the server entry of a source's credential: a user and password, or a bearer header for a token.
func mavenServer(s Source) string {
	id := "<server><id>" + html.EscapeString(s.Name) + "</id>"
	switch {
	case s.Secret == "":
		return ""
	case s.User == "":
		return id + "<configuration><httpHeaders><property><name>Authorization</name><value>Bearer " +
			html.EscapeString(s.Secret) + "</value></property></httpHeaders></configuration></server>"
	}
	return id + "<username>" + html.EscapeString(s.User) + "</username><password>" + html.EscapeString(s.Secret) + "</password></server>"
}
