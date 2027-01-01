package installcli

import (
	"slices"
	"strings"
)

// startOrder are the table's providers in the order a start takes them: codex first, then the table's.
func startOrder() []string {
	names := []string{runtime}
	for _, p := range providers {
		if p.Name != runtime {
			names = append(names, p.Name)
		}
	}
	return names
}

// withSessions is the table with the runtimes of the login records of dir, in startOrder: the first
// connected one the primary and every other one an extra runtime (the server's --extra-runtime). With
// no usable session the table is returned as it is. A name in skip is not signed in.
func withSessions(m Images, dir string, skip ...string) (Images, error) {
	m.Primary, m.Extras, m.Providers, m.SessionsRead = Connected{}, nil, "", false
	var usable []string
	for _, name := range startOrder() {
		s, found, err := LoadSession(dir, name)
		if err != nil && len(m.Extras) > 0 { // a record past the second never stopped a start
			continue
		}
		if err != nil {
			return m, err
		}
		if !found || !s.Usable || slices.Contains(skip, name) {
			continue
		}
		usable = append(usable, name)
		m.Providers = strings.Join(usable, ",")
		proxy := providerNamed(name).proxy(m)
		if s.Proxy != "" {
			proxy = s.Proxy
		}
		c := Connected{Name: name, Identity: s.Image, Proxy: proxy}
		if m.Primary.Name == "" {
			m.Primary = c
		} else {
			m.Extras = append(m.Extras, c)
		}
	}
	m.SessionsRead = true
	return m, nil
}
