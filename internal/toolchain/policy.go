package toolchain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ParsePolicy reads a policy file: tab-separated rows, a # line a comment. Rows: revision R; pinned on|off; image
// ECOSYSTEM V1,V2 REPOSITORY TAG (TAG holds {v}); default ECOSYSTEM V; tool maven|gradle V; pin ECOSYSTEM V DIGEST; deny
// DIGEST. Every error names its line.
func ParsePolicy(data []byte) (*Policy, error) {
	p := &Policy{Tools: map[string]string{}, images: map[string]imageRow{}, defaults: map[string]string{}, pins: map[[2]string]string{}}
	for i, l := range strings.Split(string(data), nl) {
		if l = strings.TrimRight(l, " "); l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if err := p.row(strings.Split(l, string(rune(9)))); err != nil {
			return nil, fmt.Errorf("policy line %d: %w", i+1, err)
		}
	}
	if p.Revision == "" {
		return nil, errors.New("policy: no revision row")
	}
	for eco, r := range p.images {
		for _, v := range r.versions {
			if _, ok := p.pins[[2]string{eco, v}]; p.Pinned && !ok {
				return nil, fmt.Errorf("policy: pinned mode, and %s %s has no pin", eco, v)
			}
		}
	}
	for k := range p.pins {
		if !slices.Contains(p.images[k[0]].versions, k[1]) {
			return nil, fmt.Errorf("policy: the pin of %s %s names no allowed version", k[0], k[1])
		}
	}
	for eco, v := range p.defaults {
		if !slices.Contains(p.images[eco].versions, v) {
			return nil, fmt.Errorf("policy: the default %s %s is not an allowed version", eco, v)
		}
	}
	return p, nil
}
