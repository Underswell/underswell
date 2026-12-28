package tdd

// SwiftPinVersion is the pin version of the Swift observer, observer-swift; Go's PinVersion stays 7.
const SwiftPinVersion = 1

// Swift is the Swift profile: the Linux agents edit and commit on the installed sandbox image (no image of its own,
// section 4.3), the tests run on the Mac, the command is the approved observer-swift, and the control table is the
// Swift one. Nothing registers it: the product that runs it on the Mac is a later part, and until the approved command
// exists (SWO1) a workflow built from the profile has a tool without an argv, which product.Check refuses.
func Swift() Profile {
	return Profile{Language: "swift", Command: "observer-swift", PinVersion: SwiftPinVersion, Decode: DecodeSwiftInput, Control: swiftControl, Image: ""}
}
