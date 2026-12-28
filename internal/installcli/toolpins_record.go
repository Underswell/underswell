package installcli

import (
	"path/filepath"
	"slices"
	"strings"

	"underswell/internal/toolchain"
)

// toolPinsRecord is the installation's overlay of the toolchain policy in the state directory: rows pinned on, pin
// ECOSYSTEM V DIGEST and deny DIGEST only. It narrows the release policy and never widens it; the application mounts it
// read-only. No secret, so mode 0644: the application's user reads it through the mount.
const toolPinsRecord = "toolchain-pins.tsv"

var toolPinsTab = string(rune(9))

// toolPinsPath is where the overlay is recorded in dir.
func toolPinsPath(dir string) string { return filepath.Join(dir, toolPinsRecord) }

// toolPins is the overlay read into its rows.
type toolPins struct {
	Pinned bool
	Pins   map[[2]string]string // ecosystem and version to the digest
	Denies []string
}

// readToolPins reads overlay text. It trusts nothing: the rows are checked against the release policy by checkToolPins.
func readToolPins(text string) toolPins {
	o := toolPins{Pins: map[[2]string]string{}}
	for _, l := range strings.Split(text, newline) {
		f := strings.Split(strings.TrimRight(l, " "), toolPinsTab)
		switch {
		case f[0] == "pinned" && len(f) == 2:
			o.Pinned = f[1] == "on"
		case f[0] == "pin" && len(f) == 4:
			o.Pins[[2]string{f[1], f[2]}] = f[3]
		case f[0] == "deny" && len(f) == 2 && !slices.Contains(o.Denies, f[1]):
			o.Denies = append(o.Denies, f[1])
		}
	}
	return o
}

// text is the overlay in its one form: pinned, then the pins by ecosystem and version, then the denies sorted.
func (o toolPins) text() string {
	var rows []string
	if o.Pinned {
		rows = append(rows, "pinned"+toolPinsTab+"on")
	}
	keys := make([][2]string, 0, len(o.Pins))
	for k := range o.Pins {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return strings.Compare(a[0]+" "+a[1], b[0]+" "+b[1]) })
	for _, k := range keys {
		rows = append(rows, "pin"+toolPinsTab+k[0]+toolPinsTab+k[1]+toolPinsTab+o.Pins[k])
	}
	for _, d := range slices.Sorted(slices.Values(o.Denies)) {
		rows = append(rows, "deny"+toolPinsTab+d)
	}
	if len(rows) == 0 {
		return ""
	}
	return strings.Join(rows, newline) + newline
}

// checkToolPins is the overlay laid on the release policy, parsed whole: the merged text, or the refusal.
func checkToolPins(policy []byte, text string) ([]byte, error) {
	return toolchain.MergeOverlay(policy, []byte(text))
}
