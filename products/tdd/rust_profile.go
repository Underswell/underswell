package tdd

// RustPinVersion is the pin version of the Rust observer, observer-rust; Go has its own PinVersion.
const RustPinVersion = 4 // 4: the UTF-8 character type; 2: a writable copy that answers git; 3: no project rustc wrapper and
// RUSTC_BOOTSTRAP=-1 for the test executables

// Rust is the Rust profile: rustc and cargo with no vendored crate in the approved Rust image, observed by
// observer-rust, with the Rust control table.
func Rust() Profile {
	return Profile{Language: "rust", Command: "observer-rust", PinVersion: RustPinVersion, Decode: DecodeRustInput, Control: rustControl, Image: "rust"}
}
