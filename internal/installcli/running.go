package installcli

import (
	"errors"
	"slices"
	"strings"
)

var errUnknownArgs = errors.New("the running application's arguments are not ones this command knows: nothing was replaced")

// servingRuntimes reads, whole and in order, the command of an application's container: the primary and
// then the extras. None is the page, or the placeholder that stands for nobody.
func servingRuntimes(command []string, m Images) ([]Connected, error) {
	if len(command) == 0 || slices.Contains(command, "--wizard") {
		return nil, nil
	}
	known := map[string]bool{} // the composition's own flags
	for _, line := range strings.Split(composeText, newline) {
		if flag, ok := strings.CutPrefix(strings.TrimSpace(line), "- --"); ok {
			name, _, _ := strings.Cut(flag, "=")
			known[name] = true
		}
	}
	values := map[string][]string{}
	for i, arg := range command {
		flag, ok := strings.CutPrefix(arg, "--")
		name, value, _ := strings.Cut(flag, "=")
		if i == 0 && arg != "underswell" || i > 0 && (!ok || !known[name]) {
			return nil, errUnknownArgs
		}
		if strings.HasPrefix(name, "extra-") && len(values[name]) > min(len(values["extra-runtime"]),
			len(values["extra-identity-image"]), len(values["extra-proxy-image"])) {
			return nil, errUnknownArgs
		}
		values[name] = append(values[name], value)
	}
	var out []Connected
	for _, prefix := range []string{"", "extra-"} {
		names, ids, proxies := values[prefix+"runtime"], values[prefix+"identity-image"], values[prefix+"proxy-image"]
		if len(ids) != len(names) || len(proxies) != len(names) || prefix == "" && len(names) != 1 {
			return nil, errUnknownArgs
		}
		for i, name := range names {
			c := Connected{name, ids[i], proxies[i]}
			if providerNamed(name).Name == "" || slices.ContainsFunc(out, func(o Connected) bool { return o.Name == name }) ||
				!imagePattern.MatchString(c.Identity) || !imagePattern.MatchString(c.Proxy) {
				return nil, errUnknownArgs
			}
			out = append(out, c)
		}
	}
	// Nobody signed in is codex with the identity base, of any release, in the identity's place.
	repo, _, _ := strings.Cut(out[0].Identity, "@")
	base, _, _ := strings.Cut(m.Base, "@")
	if repo == base || out[0].Identity == m.Identity {
		if len(out) > 1 {
			return nil, errUnknownArgs
		}
		return nil, nil
	}
	return out, nil
}
