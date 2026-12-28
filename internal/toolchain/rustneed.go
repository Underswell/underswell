package toolchain

import "regexp"

// rustRelease is a Rust release, with or without its patch.
var rustRelease = regexp.MustCompile("^([0-9]+[.][0-9]+)(?:[.][0-9]+)?$")

// ReadRust gives the Rust versions a project file declares: the channel of rust-toolchain.toml (or of the older
// rust-toolchain file, a bare channel or the same table) and the rust-version of a Cargo.toml, with spaces or tabs
// around the equals sign, in a table, as a dotted key (package.rust-version, toolchain.channel) or in a one-line
// inline table (toolchain = { channel = "1.98" }). A rust-version taken from the workspace is no declaration.
// The channel is read as written: RustVersion judges it. A value in any form but a plain one-line string, a
// declaration in an inline table that cannot be read, or an inline table of toolchain, package, project (the older name of package) or workspace that cannot be read whole on its
// line (it goes on in the next lines, or holds a table) is refused with its line, not skipped.
func ReadRust(file string, data []byte) ([]Declared, error) {
	return readRust(file, data)
}
