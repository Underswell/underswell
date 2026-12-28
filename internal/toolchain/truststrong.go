package toolchain

import "underswell/internal/imagetrust"

// rank orders the trust levels: the policy's own is the least, insecure-transport the most.
func rank(level string) int {
	switch level {
	case imagetrust.InsecureTransport:
		return 2
	case imagetrust.UntrustedPublisher:
		return 1
	}
	return 0
}

// Strongest is the one trust a task records for its images (the base and the extra runtimes): the highest level, and
// the first image's host among equals. No image is the policy's.
func Strongest(all []Trust) Trust {
	best := Trust{Level: TrustPolicy}
	for _, t := range all {
		if rank(t.Level) > rank(best.Level) {
			best = t
		}
	}
	return best
}
