package toolchain

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

// ParseSum reads a publisher checksum file: one lower- or upper-case hex digest of the distribution's algorithm,
// alone or followed by a file name.
func ParseSum(d Dist, body []byte) (string, error) {
	f := strings.Fields(string(body))
	n := map[string]int{"sha256": 64, "sha512": 128}[d.Alg]
	if len(f) == 0 || len(f) > 2 || len(f[0]) != n || strings.Trim(strings.ToLower(f[0]), "0123456789abcdef") != "" {
		return "", errors.New("the " + d.Alg + " file of " + d.Tool + " " + d.Version + " is not one " + d.Alg + " digest")
	}
	return strings.ToLower(f[0]), nil
}

// Verify reads the fetched distribution and checks it against the publisher's digest and, when the wrapper declares
// one, the project's distributionSha256Sum (checked when present, never required). It gives the distribution's sha256
// to record; the distribution is used only when Verify passes.
func Verify(d Dist, data io.Reader, publisher, project string) (string, error) {
	h256, h512 := sha256.New(), sha512.New()
	if _, err := io.Copy(io.MultiWriter(h256, h512), data); err != nil {
		return "", err
	}
	s256 := hex.EncodeToString(h256.Sum(nil))
	got := map[string]string{"sha256": s256, "sha512": hex.EncodeToString(h512.Sum(nil))}[d.Alg]
	switch {
	case got == "" || got != strings.ToLower(publisher):
		return "", errors.New("the " + d.Tool + " " + d.Version + " distribution does not match the publisher's " + d.Alg)
	case project != "" && s256 != strings.ToLower(project):
		return "", errors.New("the " + d.Tool + " " + d.Version + " distribution does not match the wrapper's distributionSha256Sum " + project)
	}
	return s256, nil
}
