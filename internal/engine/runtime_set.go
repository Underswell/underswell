package engine

import "fmt"

// One engine process runs its primary runtime, with the unit's images, and the extra runtime of its
// flags, with its own images; each attempt runs on the runtime its selection names, and nothing falls
// back to another.

// RuntimeImages is one configured runtime and the two images its attempts start on.
type RuntimeImages struct {
	Runtime                   Runtime
	IdentityImage, ProxyImage string
}

// runtimesOf is c's configured runtimes: the primary with the unit's images first, then Extra.
func runtimesOf(c Config) []RuntimeImages {
	return append([]RuntimeImages{{Runtime: c.Runtime, IdentityImage: c.IdentityImage, ProxyImage: c.ProxyImage}}, c.Extra...)
}

// checkRuntimes refuses configured runtimes that cannot all run. The first is the primary, whose ports
// New has checked: its model must be in its catalog, with New's text. Each other one needs a runtime and
// both images, and no name may be configured twice.
func checkRuntimes(set []RuntimeImages, model string) error {
	if err := set[0].Runtime.ValidateModel(model); err != nil {
		return fmt.Errorf("engine: Model: %w", err)
	}
	seen := map[string]bool{}
	for i, r := range set {
		switch {
		case r.Runtime == nil:
			return fmt.Errorf("engine: extra runtime %d is not set", i)
		case r.IdentityImage == "" || r.ProxyImage == "":
			return fmt.Errorf("engine: the %s runtime has no identity image or no proxy image", r.Runtime.Name())
		case seen[r.Runtime.Name()]:
			return fmt.Errorf("engine: the %s runtime is configured twice", r.Runtime.Name())
		}
		seen[r.Runtime.Name()] = true
	}
	return nil
}

// runtimeOf is the configured runtime of that name, if there is one.
func runtimeOf(set []RuntimeImages, name string) (RuntimeImages, bool) {
	for _, r := range set {
		if r.Runtime.Name() == name {
			return r, true
		}
	}
	return RuntimeImages{}, false
}
