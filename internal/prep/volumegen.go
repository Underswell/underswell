package prep

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

// randomBytes is where a generation's random bits come from; it is a variable so that it can be replaced.
var randomBytes io.Reader = rand.Reader

// VolumePrefix is the start of the name of every generation of a project's cache volume for a key: a versioned prefix
// (uw-deps2-), the project and the key's first 12 hex digits. The older deterministic form, uw-deps-<project>-<key12>, is
// another space: it is ignored, never reused and never removed.
func VolumePrefix(project, key string) (string, error) {
	if !projectName.MatchString(project) || len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" {
		return "", errors.New("prep: no cache volume for project " + project)
	}
	return "uw-deps2-" + project + "-" + key[:12] + "-", nil
}

// IsGeneration says whether name is a generation of the project's cache volume for the key: the prefix and 32 hex digits.
func IsGeneration(project, key, name string) bool {
	p, err := VolumePrefix(project, key)
	rest, ok := strings.CutPrefix(name, p)
	return err == nil && ok && len(rest) == 32 && strings.Trim(rest, "0123456789abcdef") == ""
}

// newGeneration names a new generation; it is a variable so that it can be replaced.
var newGeneration = newGenerationReal

// newGenerationReal is the prefix and 128 bits from crypto/rand in lowercase hex.
func newGenerationReal(project, key string) (string, error) {
	p, err := VolumePrefix(project, key)
	if err != nil {
		return "", err
	}
	var b [16]byte
	if _, err := io.ReadFull(randomBytes, b[:]); err != nil {
		return "", err
	}
	return p + hex.EncodeToString(b[:]), nil
}
