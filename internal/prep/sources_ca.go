package prep

import (
	"errors"
	"strconv"
)

// caOf gives the CA bundle of the sources of one tool. The variable that names the bundle applies to the whole tool, so
// a source with a CA bundle must be the ONLY source of the preparation for that ecosystem, and it must be a mirror, the
// mode that replaces the public registry: an additional or scoped source keeps the public registry beside it, and the
// one bundle would then also be the trust of the public registry (the second review). Anything else is refused by name.
// The bundle supplements the system roots; a check of the source (CK2's probe) uses the bundle alone, so a check can be
// stricter than a preparation.
func caOf(tool string, ss []Source) (string, error) {
	for _, s := range ss {
		if s.CA == "" {
			continue
		}
		if len(ss) != 1 {
			return "", errors.New("prep: " + tool + " takes a CA bundle only on its one company source, and the source " + s.Name + " has one among " + strconv.Itoa(len(ss)))
		}
		if s.Mode != "mirror" {
			return "", errors.New("prep: " + tool + " takes a CA bundle only on a mirror, which replaces the public registry, and the source " + s.Name + " has the mode " + s.Mode)
		}
	}
	if len(ss) == 1 {
		return ss[0].CA, nil
	}
	return "", nil
}

// withCA lays the mirror's CA bundle into the recipe: the file /tmp/uw/ca.pem and the variable env naming it. The
// deps proxy only tunnels, so the tool itself checks the registry's certificate against this file.
func withCA(r Recipe, tool, env string, ss []Source) (Recipe, error) {
	ca, err := caOf(tool, ss)
	if err != nil || ca == "" {
		return r, err
	}
	r.Files = append(r.Files, BundleFile{"/tmp/uw/ca.pem", ca})
	r.Env = append(r.Env, env+"=/tmp/uw/ca.pem")
	return r, nil
}

// noCA refuses a source with a CA bundle for a tool whose trust store is a binary file that the bundle cannot carry
// (a Java trust store): a named refusal before any file is written, in place of a certificate error in the container.
func noCA(tool string, ss []Source) error {
	for _, s := range ss {
		if s.CA != "" {
			return errors.New("prep: " + tool + " takes no CA bundle yet, and the source " + s.Name + " has one")
		}
	}
	return nil
}
