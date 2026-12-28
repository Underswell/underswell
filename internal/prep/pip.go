package prep

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

var (
	// reqName is the distribution name a requirement line starts with; runs of - _ . are one dash (PEP 503).
	reqName  = regexp.MustCompile("^([A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?)")
	nameRuns = regexp.MustCompile("[-_.]+")
)

// Pip is the pip recipe: wheels only (no setup.py runs), into /out/pylib, from the requirement list the engine renders
// at /tmp/uw/requirements.txt (Requirements); hashed when a lock file converter wrote it.
func Pip(hashed bool) Recipe {
	argv := []string{"/usr/bin/python3", "-m", "pip", "install", "--no-cache-dir", "--target", "/out/pylib", "--only-binary=:all:",
		"--report", "/out/pip-report.json", "-r", "/tmp/uw/requirements.txt"}
	if hashed {
		argv = append(argv, "--require-hashes", "--no-deps")
	}
	return Recipe{Version: "pip-2", Argv: argv, Env: []string{"HOME=/tmp", "PIP_DISABLE_PIP_VERSION_CHECK=1", viaProxy},
		Hosts: []string{"pypi.org:443", "files.pythonhosted.org:443"}, Keep: []string{"pylib", "pip-report.json"}, Dirs: []string{"pylib"}}
}

// normal is a distribution name in PEP 503 form.
func normal(name string) string { return nameRuns.ReplaceAllString(strings.ToLower(name), "-") }

// Requirements is the project's requirements.txt without the lines of the packages its admin excluded, and the
// requirements dropped. The lines are read as pip reads them (pipLines): a requirement that continues over several
// lines is one, whose first physical line may name nothing, and it goes whole. A line that includes another file, sets
// an option, installs a path or a URL, or names no distribution is refused: the list must stand alone and come from
// the index.
func Requirements(data string, excluded []string) (kept string, dropped []string, err error) {
	var out []string
	for _, l := range pipLines(data) {
		switch m := reqName.FindString(l.Text); {
		case l.Text == "":
			out = append(out, l.Raw...)
		case m == "" || strings.Contains(l.Text, "://") || strings.Contains(l.Text, " @ "):
			return "", nil, errors.New("prep: the requirement " + l.Text + " is not a distribution from the index")
		case slices.ContainsFunc(excluded, func(e string) bool { return normal(e) == normal(m) }):
			args, _ := splitOptions(l.Text)
			dropped = append(dropped, args)
		default:
			out = append(out, l.Raw...)
		}
	}
	return strings.Join(out, nl), dropped, nil
}
