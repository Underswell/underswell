package product

// checkRemoteTools is the composition check of p's remote tools: a remote tool is described by its Exec alone, its
// steps are commands the owner approved by name, it records a kind p registers, and p has no start step, which would
// run in a sandbox the tool never uses.
func checkRemoteTools(p Product, kinds, agrees map[string]bool, bad func(format string, args ...any)) {
	remote := false
	for _, t := range p.Tools {
		if t.Exec == nil {
			continue
		}
		remote = true
		if t.Argv != nil || t.Timeout != 0 || t.OutputCap != 0 || t.Result != nil {
			bad("remote tool %q also sets an argv, timeout, output cap or result of a sandbox tool", t.Name)
		}
		for _, why := range t.Exec.remoteProblems(approvedArgv) {
			bad("remote tool %q: %s", t.Name, why)
		}
		if !kinds[t.Kind] {
			bad("tool %q records kind %q, which the product does not register", t.Name, t.Kind)
		} else if !agrees[t.Kind] {
			bad("kind %q of tool %q has no agreement function", t.Kind, t.Name)
		}
		if t.Subject == "" {
			bad("tool %q has no subject", t.Name)
		}
	}
	if remote && p.StartStep != nil {
		bad("a product with a remote tool takes no start step")
	}
}
