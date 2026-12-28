package openimage

// Visit is how far a machine was entered.
type Visit int

const (
	VisitHelper      Visit = iota // the key file or our own helper: nothing is known of the machine
	Connected                     // the list reached its end
	Incomplete                    // connected, not everything was found
	NoAnswer                      // no connection
	LoginFailed                   // the login did not succeed
	OtherFingerprint              // the machine shows another host key; no login was tried
)

// Ask is one visit of a machine by the key file at Key, which stays where it is.
type Ask struct {
	Address, Key string // USER@HOST or USER@HOST:PORT, and the path of the key file on the daemon's host
	Want         string // the host fingerprint; "": any, the first of ed25519, ecdsa and rsa
	Full         bool   // run the list of the system; else ask only the system and its version
}

// Entered is what a visit found. Offered is the fingerprint seen instead of the wanted one.
type Entered struct {
	Outcome                                 Visit
	HostKey, Fingerprint, KeyPrint, Offered string
	Found
	Err  error // of VisitHelper, for the log
	Left error // of the clean-up after a visit that failed, for the log
}

var outcomes = map[int]Visit{10: NoAnswer, 11: LoginFailed, 12: OtherFingerprint, 13: Incomplete, 14: VisitHelper}
