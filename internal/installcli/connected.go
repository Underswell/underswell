package installcli

// Connected is one runtime the server starts with: a provider whose last login found a usable
// session, with the identity image that login built and the provider's proxy image.
type Connected struct{ Name, Identity, Proxy string }

// extras are the runtimes beside the primary, in the order they serve.
func (m Images) extras() []Connected {
	return m.Extras
}

// primary is the runtime the server starts with. With no provider connected it is codex with
// the identity base in the identity image's place: the server starts, and an attempt stops
// at its first model call until a login (underswell status says so).
func (m Images) primary() Connected {
	if m.Primary.Name != "" {
		return m.Primary
	}
	identity := m.Identity
	if identity == "" {
		identity = m.Base
	}
	return Connected{Name: runtime, Identity: identity, Proxy: m.Proxy}
}
