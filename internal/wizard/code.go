// Package wizard is the server side of the web setup wizard: the one-time setup code, the state the pages read and the
// three routes. It reaches the accounts only through the auth service and never writes a host file.
package wizard

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
)

// codeBytes is the size of the setup code before encoding: 256 bits, so no rate limit is needed.
const codeBytes = 32

var codePattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")

// NewCode reads a setup code from random: 43 characters of base64url without padding. A short read is an error.
func NewCode(random io.Reader) (string, error) {
	b := make([]byte, codeBytes)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", fmt.Errorf("read the setup code: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ParseCode reports whether s has the exact form of a setup code.
func ParseCode(s string) bool { return codePattern.MatchString(s) }

// HashHex is the SHA-256 of code in lowercase hex: all the server is ever given.
func HashHex(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// compare is the constant-time comparison, held in a variable so that its use can be observed.
var compare = subtle.ConstantTimeCompare

// Matches reports, in constant time, whether code hashes to hashHex. An empty hashHex matches nothing.
func Matches(hashHex, code string) bool {
	return compare([]byte(hashHex), []byte(HashHex(code))) == 1
}
