package prep

// cargoConfig is the one cargo configuration of a preparation, rendered by Underswell (owner requirement R-1): the
// public registry over the sparse protocol, nothing else. The repository's .cargo/config.toml is not an input and
// CARGO_HOME is empty, so a repository cannot redirect where crates come from; a company registry is added only from
// a source defined in the console (slice 2).
const cargoConfig = "[registries.crates-io]" + nl + "protocol = " + quote + "sparse" + quote + nl + nl + "[net]" + nl + "retry = 3" + nl

// Cargo is the Rust recipe: cargo vendor of exactly the crates Cargo.lock names (--locked), into /out/vendor, which the
// observer reads as its directory source at /opt/uw/vendor. stubs are CargoStubs of the start tree; their names are not
// in the key, since cargo vendor gives the same tree whatever auto-found targets exist (a target named in Cargo.toml is
// in the manifest, which is in the key). No build script runs. The toolchain is /opt/uw/rust, the image's own, never
// the repository's rust-toolchain file.
func Cargo(stubs []BundleFile) Recipe {
	return Recipe{Version: "cargo-3", Hosts: []string{"index.crates.io:443", "static.crates.io:443"}, Keep: []string{"vendor"}, Dirs: []string{"vendor"},
		Argv:  []string{"/opt/uw/rust/bin/cargo", "vendor", "--locked", "--config", "/tmp/uw/cargo.toml", "/out/vendor"},
		Env:   []string{"HOME=/tmp", "CARGO_HOME=/tmp/cargo-home", "PATH=/opt/uw/rust/bin:/usr/bin:/bin", "CARGO_TERM_COLOR=never", viaProxy},
		Files: append([]BundleFile{{"/tmp/uw/cargo.toml", cargoConfig}}, stubs...)}
}
