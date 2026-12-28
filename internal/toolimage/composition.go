package toolimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// LabelComposition carries a composed image's composition digest.
const LabelComposition = "uw.composition"

// Composition is the digest of a composition's input: the full digests of the base, the runtimes and the core, and the
// generated Dockerfile, whose every COPY names one of those images or a file of the build's context (each with its mode and
// content). The same input gives the same digest whatever the Id a build of it gets; the Id stays evidence.
func Composition(s Spec, df string) string {
	h := sha256.New()
	parts := []string{"composition-1", s.Base.Digest, s.CoreID}
	for _, r := range s.Runtimes {
		parts = append(parts, r.Digest)
	}
	parts = append(parts, df)
	for _, f := range contextFiles(s) {
		parts = append(parts, f.Name, fmt.Sprintf("%04o", f.Mode), f.Body)
	}
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s"+string(rune(10)), len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// composedImage gives the Id of the image of df's composition that is already present, else builds it, labelled with the
// composition digest and tagged with its first twelve digits, offline and with no pull.
func composedImage(ctx context.Context, d Docker, s Spec, df string) (string, error) {
	comp := Composition(s, df)
	if r, err := d.Run(ctx, nil, "image", "ls", "--no-trunc", "--quiet", "--filter=label="+LabelComposition+"="+comp); err == nil {
		for _, l := range strings.Fields(r.Stdout) {
			if digestForm.MatchString(l) {
				return l, nil
			}
		}
	}
	var in io.Reader = strings.NewReader(df)
	if c, err := Context(s, df); err != nil {
		return "", err
	} else if c != nil {
		in = bytes.NewReader(c)
	}
	r, err := d.Run(ctx, in, "build", "-q", "--network=none", "--pull=false", "--label="+LabelComposition+"="+comp, "-t", "uw-composed:"+comp[:12], "-")
	id := strings.TrimSpace(r.Stdout)
	if err != nil || !digestForm.MatchString(id) {
		return "", errors.New("toolimage: the composed image did not build: " + strings.TrimSpace(r.Stderr))
	}
	return id, nil
}
