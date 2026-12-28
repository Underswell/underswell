package machines

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// Fingerprint is ssh's SHA256 fingerprint of a known_hosts line, "" for no such line.
func Fingerprint(line string) string {
	f := strings.Fields(line)
	if len(f) < 3 {
		return ""
	}
	blob, err := base64.StdEncoding.DecodeString(f[2])
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}
