package pkgsource

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
)

// checkCA checks the CA bundle of a package source. An empty bundle is fine.
// Otherwise it is at most 65536 bytes of one or more CERTIFICATE PEM blocks
// whose bytes parse as x509 certificates, with only white space around them.
// Its errors begin with "ca:" and never hold any part of ca.
func checkCA(ca string) error {
	const maxCABytes = 65536
	const begin = "-----BEGIN "
	const end = "\n-----END CERTIFICATE-----"

	if ca == "" {
		return nil
	}
	if len(ca) > maxCABytes {
		return errors.New("ca: length exceeds limit")
	}

	bundle := strings.TrimSpace(ca)
	if bundle == "" {
		return errors.New("ca: missing certificate")
	}
	for bundle != "" {
		footer := strings.Index(bundle, end)
		if !strings.HasPrefix(bundle, begin) || footer < 0 {
			return errors.New("ca: invalid certificate PEM")
		}
		encoded := bundle[:footer+len(end)]
		// A second opening line could let pem.Decode skip a malformed block.
		if strings.Contains(encoded, "\n"+begin) {
			return errors.New("ca: invalid certificate PEM")
		}
		block, _ := pem.Decode([]byte(encoded))
		if block == nil || block.Type != "CERTIFICATE" {
			return errors.New("ca: invalid certificate PEM")
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return errors.New("ca: invalid certificate data")
		}
		bundle = strings.TrimSpace(bundle[len(encoded):])
	}
	return nil
}
