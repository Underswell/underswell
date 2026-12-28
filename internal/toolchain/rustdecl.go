package toolchain

import (
	"path"
	"strings"
)

// readRust is ReadRust: it reads the declarations of one file, line by line. A byte order mark at the start of the file is
// skipped as cargo does; kept, it would hide the key of the first line, and a version declared there would never be
// compared with the pinned patch (fifth review).
func readRust(file string, data []byte) ([]Declared, error) {
	var out []Declared
	name := path.Base(file)
	want := ""
	switch {
	case strings.HasPrefix(name, "rust-toolchain"):
		want = "channel"
	case name == "Cargo.toml":
		want = "rust-version"
	}
	for i, l := range strings.Split(strings.TrimPrefix(string(data), rustBom), nl) {
		l = strings.TrimSpace(l)
		refuse := func() error {
			if len(l) > 60 {
				l = l[:60] + "..."
			}
			return &Refusal{"the Rust " + want, file, i + 1, "write it as " + want + " = " + dq + "1.85" + dq + " on one line, a plain string between quotes, as a key or in a one-line inline table: " + l}
		}
		parts, value, ok := rustKeyPath(l)
		if !ok || want == "" {
			if name == "rust-toolchain" && len(out) == 0 && l != "" && !strings.HasPrefix(l, "#") && !strings.Contains(l, "=") && !strings.HasPrefix(l, "[") {
				out = append(out, Declared{"rust", "channel", l, file, i + 1})
			}
			continue
		}
		last := parts[len(parts)-1]
		switch {
		case last == want:
			if v, plain := rustString(value); plain {
				out = append(out, Declared{"rust", want, v, file, i + 1})
			} else if !rustInherits(parts, value, want) {
				return nil, refuse()
			}
		case rustHas(parts, want):
			if !rustInherits(parts, value, want) {
				return nil, refuse()
			}
		case strings.HasPrefix(value, "{") && (rustMentions(rustLoose(value), want) || last == "toolchain" || last == "package" || last == "project" || last == "workspace"):
			pairs, closed := rustInline(value)
			if !closed {
				return nil, refuse()
			}
			for _, p := range pairs {
				switch {
				case p.key[len(p.key)-1] == want && p.str:
					out = append(out, Declared{"rust", want, p.val, file, i + 1})
				case rustHas(p.key, want) && !(p.key[len(p.key)-1] == "workspace" && !p.str && rustInherits(p.key, p.val, want)):
					return nil, refuse()
				}
			}
		}
	}
	return out, nil
}
