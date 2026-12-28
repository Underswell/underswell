package toolchain

import (
	"slices"
	"strings"
)

// RustVersion is the Rust X.Y a project needs, for the policy's allowed minors: a released channel (1.85 or 1.85.0)
// exactly, and a rust-version at least. A channel of stable is the policy's default; beta, nightly and a dated
// channel are refused, because the policy allows released versions only. A pin that the policy does not allow, or
// that is below a rust-version, is refused.
func RustVersion(ds []Declared, allowed []string) (Need, error) {
	var need Need
	for _, d := range ds {
		if d.Ecosystem != "rust" {
			continue
		}
		m := rustRelease.FindStringSubmatch(d.Value)
		switch {
		case d.What == "channel" && d.Value == "stable":
			continue
		case m == nil:
			return Need{}, &Refusal{"the Rust " + d.What + " " + d.Value, d.File, d.Line, "it is not a released version such as 1.85 or 1.85.0: beta, nightly and dated channels are not allowed"}
		case d.What == "channel":
			if !slices.Contains(allowed, m[1]) {
				return Need{}, &Refusal{"the Rust " + d.Value, d.File, d.Line, "the toolchain policy allows rust " + strings.Join(allowed, ", ")}
			}
			if need.Exact && need.Version != m[1] {
				return Need{}, &Refusal{"the Rust " + d.Value, d.File, d.Line, "it does not agree with the Rust " + need.Version + " of " + need.From.at()}
			}
			need = Need{"rust", "rust", m[1], true, d}
		case !need.Exact && (need.Version == "" || compareVersions(m[1], need.Version) > 0):
			need = Need{"rust", "rust", m[1], false, d}
		}
	}
	for _, d := range ds {
		if m := rustRelease.FindStringSubmatch(d.Value); d.What == "rust-version" && m != nil && need.Exact && compareVersions(m[1], need.Version) > 0 {
			return Need{}, &Refusal{"the Rust " + need.Version, need.From.File, need.From.Line, "the rust-version " + d.Value + " of " + d.at() + " is higher"}
		}
	}
	return need, nil
}
