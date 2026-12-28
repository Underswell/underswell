package engine

// The crash points of the e2e build's W7 hook (crash_e2e.go): after a phase is settled and before
// its verdict (case 2), and after its verdict and before the next phase opens (case 3). The
// production build's hook ignores them (crash_off.go).
const (
	crashAfterSettle  = "settled"
	crashAfterVerdict = "verdict"
)
