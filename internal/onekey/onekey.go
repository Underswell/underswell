// Package onekey is the secret a person is given once: the setup code of the first password, and the key of a link
// (users design v3, section 3). It is 256 bits, so no limit of attempts is needed, and only its SHA-256 is stored. Both
// forms of that digest, the bytes and the hexadecimal text, come from the same sum. How long a key lives is for its
// user to say.
package onekey

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
)

// compare is the constant-time comparison, held in a variable so that its use can be observed.
var compare = subtle.ConstantTimeCompare

// size is the key before encoding: 256 bits.
const size = 32

var pattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")

// NewCode reads a key from random: 43 characters of base64url without padding. A short read is an error.
func NewCode(random io.Reader) (string, error) {
	b := make([]byte, size)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", fmt.Errorf("read the setup code: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ParseCode reports whether s has the exact form of a key.
func ParseCode(s string) bool { return pattern.MatchString(s) }

// Sum is the SHA-256 of key: all that is ever stored.
func Sum(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// HashHex is Sum in lowercase hex: all the server is ever given.
func HashHex(key string) string { return hex.EncodeToString(Sum(key)) }

// Matches reports, in constant time, whether key hashes to hashHex. An empty hashHex matches nothing.
func Matches(hashHex, key string) bool {
	return compare([]byte(hashHex), []byte(HashHex(key))) == 1
}
