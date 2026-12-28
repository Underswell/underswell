package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Passwords are hashed with argon2id t=3, m=64 MiB, p=4, a 16-byte salt and a 32-byte key. The
// stored hash is the PHC string, so it carries its parameters.

type argonParams struct {
	memoryKiB, time uint32
	threads         uint8
}

var passwordParams = argonParams{memoryKiB: 64 * 1024, time: 3, threads: 4}

const (
	saltSize = 16
	keySize  = 32
	// maxMemoryKiB bounds what a stored hash can ask for, so a corrupt row cannot exhaust memory.
	maxMemoryKiB = 256 * 1024
)

var b64 = base64.RawStdEncoding

// HashPassword returns the argon2id PHC string of password with a fresh random salt.
func HashPassword(password []byte) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	return hashWith(password, salt, passwordParams), nil
}

func hashWith(password, salt []byte, p argonParams) string {
	key := argon2.IDKey(password, salt, p.time, p.memoryKiB, p.threads, keySize)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memoryKiB, p.time, p.threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// VerifyPassword reports whether password matches the encoded hash, with the parameters the
// hash carries. A malformed hash never matches.
func VerifyPassword(encoded string, password []byte) bool {
	p, salt, key, ok := parseHash(encoded)
	if !ok {
		return false
	}
	got := argon2.IDKey(password, salt, p.time, p.memoryKiB, p.threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1
}

func parseHash(encoded string) (argonParams, []byte, []byte, bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return argonParams{}, nil, nil, false
	}
	var p argonParams
	var threads uint32
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memoryKiB, &p.time, &threads); n != 3 || err != nil {
		return argonParams{}, nil, nil, false
	}
	if p.memoryKiB == 0 || p.memoryKiB > maxMemoryKiB || p.time == 0 || threads == 0 || threads > 255 {
		return argonParams{}, nil, nil, false
	}
	p.threads = uint8(threads)
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return argonParams{}, nil, nil, false
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return argonParams{}, nil, nil, false
	}
	return p, salt, key, true
}

// ErrPasswordRule and ErrUsernameRule report a value outside the rules. They never carry the value.
var (
	ErrPasswordRule = errors.New("the password must be 12 to 1024 bytes of UTF-8")
	ErrUsernameRule = errors.New("the username must be 1 to 64 characters of a-z, 0-9, '.', '_' or '-'")
)

// ValidatePassword: 12 to 1024 bytes of UTF-8, no composition rules.
func ValidatePassword(password []byte) error {
	if len(password) < 12 || len(password) > 1024 || !utf8.Valid(password) {
		return ErrPasswordRule
	}
	return nil
}

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{1,64}$`)

// ValidateUsername: 1 to 64 characters of [a-z0-9._-].
func ValidateUsername(username string) error {
	if !usernamePattern.MatchString(username) {
		return ErrUsernameRule
	}
	return nil
}
