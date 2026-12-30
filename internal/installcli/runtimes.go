package installcli

import "strings"

// withSessions is the table with the runtimes of the login records of dir: codex, claude and
// opencode in that order, the first connected one the primary and the next one the extra runtime
// (the server's --extra-runtime; it takes one extra, so a third is left out). With no usable
// session the table is returned as it is.
func withSessions(m Images, dir string) (Images, error) {
	m.Primary, m.Extra, m.Providers = Connected{}, Connected{}, ""
	var usable []string
	for _, name := range []string{"codex", "claude", "opencode"} {
		if providerNamed(name).Name == "" { // a record kept for a provider this release does not list is left alone
			continue
		}
		s, found, err := LoadSession(dir, name)
		if err != nil && m.Extra.Name != "" { // a third record never stopped a start
			continue
		}
		if err != nil {
			return m, err
		}
		if !found || !s.Usable {
			continue
		}
		usable = append(usable, name)
		m.Providers = strings.Join(usable, ",")
		if m.Extra.Name != "" {
			continue
		}
		proxy := providerNamed(name).proxy(m)
		if s.Proxy != "" {
			proxy = s.Proxy
		}
		c := Connected{Name: name, Identity: s.Image, Proxy: proxy}
		if m.Primary.Name == "" {
			m.Primary = c
		} else {
			m.Extra = c
		}
	}
	return m, nil
}
