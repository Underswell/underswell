package sandbox

// HelperHardening is the decision-66 flag set of the engine's one-shot helpers (read-only root,
// the helper /tmp tmpfs, no capabilities, no-new-privileges, the limits, no network, an init),
// without a label. The end-to-end suite's own one-shot containers take it from here, never a copy.
func HelperHardening() []string { return hardeningFlags(HelperTmpfsBytes, 0) }
