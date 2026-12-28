package toolchain

import (
	"bytes"
	"fmt"
	"strings"
)

// MergeOverlay is the release policy with an installation's overlay laid after it, parsed whole. The overlay can only
// narrow the policy: its rows are pinned on, pin ECOSYSTEM V DIGEST and deny DIGEST and no others, so it cannot add an
// image, a version, a default or a tool, nor turn pinned mode off; a pin the policy already holds is a repeated row
// and is refused. It returns the merged text, which NewDynamic reads.
func MergeOverlay(policy, overlay []byte) ([]byte, error) {
	for i, l := range strings.Split(string(overlay), nl) {
		l = strings.TrimRight(l, " ")
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, string(rune(9)))
		if f[0] != "pin" && f[0] != "deny" && (f[0] != "pinned" || len(f) != 2 || f[1] != "on") {
			return nil, fmt.Errorf("overlay line %d: only the rows pinned on, pin and deny narrow the policy", i+1)
		}
	}
	merged := append(bytes.TrimRight(policy, nl), nl[0])
	merged = append(append(merged, overlay...), nl[0])
	if _, err := ParsePolicy(merged); err != nil {
		return nil, fmt.Errorf("the overlay with the release policy: %w", err)
	}
	return merged, nil
}
