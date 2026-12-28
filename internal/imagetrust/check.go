package imagetrust

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var hostForm = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// CheckHost checks that host names one registry, with an optional port.
func CheckHost(host string) error {
	name, port, hasPort := strings.Cut(host, ":")
	if len(name) > 253 || !hostForm.MatchString(name) {
		return errors.New("host: invalid registry name")
	}
	if hasPort {
		if len(port) > 5 {
			return errors.New("host: port must contain one to five digits")
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return errors.New("host: port must be a decimal number from 1 to 65535")
		}
	}
	return nil
}

// CheckLevel checks that level is a supported trust level.
func CheckLevel(level string) error {
	switch level {
	case UntrustedPublisher, InsecureTransport:
		return nil
	default:
		return errors.New("level: unsupported trust level")
	}
}

// CheckReason checks the size and content of an optional reason.
func CheckReason(reason string) error {
	if len(reason) > 500 {
		return errors.New("reason: exceeds 500 bytes")
	}
	if !utf8.ValidString(reason) {
		return errors.New("reason: invalid UTF-8")
	}
	for _, r := range reason {
		if unicode.IsControl(r) {
			return errors.New("reason: contains a control character")
		}
	}
	return nil
}

// Check returns the first error in the host, level and reason checks.
func Check(host, level, reason string) error {
	if err := CheckHost(host); err != nil {
		return err
	}
	if err := CheckLevel(level); err != nil {
		return err
	}
	return CheckReason(reason)
}
