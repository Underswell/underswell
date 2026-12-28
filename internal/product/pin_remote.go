package product

import "errors"

// RemoteFacts are the facts of a pin for a tool that runs on another machine: the name of the approved environment row,
// its identity digest, the digest of the measured environment and the digest of the command. They stand in the pin
// where a local tool's image identity stands.
type RemoteFacts struct {
	Row, Identity, Environment, Command string
}

// Check refuses facts that mix the two identities: exactly one of Image and Remote is set, and every field of Remote is set.
func (f PinFacts) Check() error {
	r := f.Remote
	switch {
	case r != nil && f.Image != "":
		return errors.New("the pin facts name both an image and a remote environment")
	case r == nil && f.Image == "":
		return errors.New("the pin facts name neither an image nor a remote environment")
	case r != nil && (r.Row == "" || r.Identity == "" || r.Environment == "" || r.Command == ""):
		return errors.New("the remote environment facts are not all set")
	}
	return nil
}

// RemotePinFacts are t's facts for a remote environment: its spec, the remote identity and no image, as copies.
func (t Tool) RemotePinFacts(r RemoteFacts, binary string) PinFacts {
	f := t.PinFacts("", binary)
	f.Remote = &r
	return f
}
