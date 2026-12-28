package engine

import (
	"errors"
	"maps"
	"path"
	"slices"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// rustSources is owner requirement R-1 for Rust, asked at the plan and again at the recipe (so a plan built by hand
// cannot skip it): the root Cargo.lock is there, and every Cargo.lock of the plan names crates.io sources only and is plain
// TOML. The refusal names the lock file and the line of the offending crate or syntax, not the first line of the file.
func rustSources(data map[string][]byte) error {
	if _, ok := data["Cargo.lock"]; !ok {
		return &toolchain.Refusal{What: "the Cargo.lock", File: "Cargo.lock", Line: 1, Why: "a Rust preparation vendors exactly the crates the root Cargo.lock names, and the plan has none"}
	}
	for _, name := range slices.Sorted(maps.Keys(data)) {
		if path.Base(name) != "Cargo.lock" {
			continue
		}
		err := prep.CargoSources(string(data[name]))
		var le *prep.LockError
		if errors.As(err, &le) {
			return &toolchain.Refusal{What: le.What, File: name, Line: le.Line, Why: le.Msg}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
