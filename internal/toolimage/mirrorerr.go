package toolimage

import (
	"errors"
	"strings"
)

// limited is the refusal of a pull that met the registry's rate limit. Behind a mirror it is the mirror's own limit.
func limited(ref string, mirror bool) error {
	if mirror {
		return errors.New("toolimage: the image mirror refused the pull of " + ref + " (toomanyrequests): try again later or ask the mirror's owner to raise its limit")
	}
	return errors.New("toolimage: Docker Hub refused the pull of " + ref + " (toomanyrequests): anonymous pulls are limited per IPv4 address or IPv6 /64; an image mirror helps on a shared network")
}

// failed is the refusal of a pull that failed or named no digest. Through a mirror the text is fixed, one of two: the
// registry's output is never repeated, so no value it might echo is.
func failed(ref, stderr string, mirror bool) error {
	if !mirror {
		return errors.New("toolimage: the pull of " + ref + " failed or named no digest: " + strings.TrimSpace(stderr))
	}
	low := strings.ToLower(stderr)
	for _, w := range []string{"unauthorized", "authentication required", "denied"} {
		if strings.Contains(low, w) {
			return errors.New("toolimage: the pull of " + ref + " from the image mirror was refused: the mirror did not accept the credential")
		}
	}
	return errors.New("toolimage: the pull of " + ref + " from the image mirror failed or named no digest")
}
