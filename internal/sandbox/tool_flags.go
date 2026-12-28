package sandbox

// toolFlags are hardeningFlags with the installation's limits; at the defaults they are
// hardeningFlags(ToolTmpfsBytes, DataTmpfsBytes) unchanged.
func toolFlags() []string {
	l := ToolLimits()
	out := hardeningFlags(l.TmpfsBytes, DataTmpfsBytes)
	for i, f := range out {
		switch f {
		case "--memory=" + memory:
			out[i] = "--memory=" + l.Memory
		case "--memory-swap=" + memory:
			out[i] = "--memory-swap=" + l.Memory
		case "--cpus=" + cpus:
			out[i] = "--cpus=" + l.CPUs
		}
	}
	return out
}
