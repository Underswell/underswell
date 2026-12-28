package prep

import (
	"errors"
	"strings"
)

// sourcesScript is the name of the second init script of a Gradle preparation that has company sources.
const sourcesScript = "/tmp/uw/uw-sources.init.gradle.kts"

// ktText is s as the body of a Kotlin string literal: backslash, quote and dollar escaped, so that no value ends the
// literal or starts a template.
func ktText(s string) string {
	bs := string(rune(92))
	return strings.NewReplacer(bs, bs+bs, string(rune(34)), bs+string(rune(34)), "$", bs+"$").Replace(s)
}

// GradleFrom is the Gradle recipe with the company sources of kinds maven and gradle-plugins rendered into a second
// init script (design 5.4): the repositories of the plugin management and of the dependency resolution of every
// build, a mirror replacing the declared ones, the credential written inside the script on the tmpfs, never as a
// property, an environment variable or an argument. Not run against a real Gradle here.
func GradleFrom(src []Source) (Rendered, error) {
	ss, err := forKind(src, "maven", "gradle-plugins")
	if err != nil {
		return Rendered{}, err
	}
	r := Gradle()
	if len(ss) == 0 {
		return Rendered{Recipe: r}, nil
	}
	if err := noCA("Gradle", ss); err != nil {
		return Rendered{}, err
	}
	clear, repos := false, ""
	for _, s := range ss {
		if s.Mode == "scoped" {
			return Rendered{}, errors.New("prep: the source " + s.Name + " has the mode scoped, which Gradle does not have")
		}
		clear = clear || s.Mode == "mirror"
		q := string(rune(34))
		repos += "    maven {" + nl + "        name = " + q + ktText(s.Name) + q + nl + "        url = uri(" + q + ktText(s.URL) + q + ")" + nl
		switch {
		case s.Secret == "":
		case s.User == "":
			repos += "        credentials(HttpHeaderCredentials::class) { name = " + q + "Authorization" + q + "; value = " + q + "Bearer " + ktText(s.Secret) + q + " }" + nl +
				"        authentication { create<HttpHeaderAuthentication>(" + q + "header" + q + ") }" + nl
		default:
			repos += "        credentials { username = " + q + ktText(s.User) + q + "; password = " + q + ktText(s.Secret) + q + " }" + nl
		}
		repos += "    }" + nl
	}
	head := "settingsEvaluated {" + nl
	body := head + "  pluginManagement.repositories {" + nl + clearLine(clear) + repos + "  }" + nl +
		"  dependencyResolutionManagement.repositories {" + nl + clearLine(clear) + repos + "  }" + nl + "}" + nl
	r.Files = append(r.Files, BundleFile{sourcesScript, body})
	r.Argv = append(r.Argv[:len(r.Argv)-1], "-I", sourcesScript, "uwResolveAll")
	r.Hosts = withHosts(r.Hosts, ss)
	secrets, pairs := secretsOf(ss)
	return Rendered{Recipe: r, Secrets: secrets, Pairs: pairs}, nil
}

func clearLine(c bool) string {
	if c {
		return "    clear()" + nl
	}
	return ""
}
