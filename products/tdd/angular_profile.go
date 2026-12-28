package tdd

// Angular is the Angular profile (step3 in the Profile shape): observer-angular runs Vitest in web/ (a prepared
// CLI project runs in its own folder), with its pin version, the Angular input and control table. Its Image is
// empty: Angular runs on the production image, so its task, like a Go task, needs no profile image; the
// server's sandbox image holds the Angular set.
func Angular() Profile {
	return Profile{Language: "angular", Command: "observer-angular", DynamicCommand: "observer-angular-node", PinVersion: AngularPinVersion, Decode: DecodeAngularInput, Control: angularControl, Ecosystem: "node"}
}
