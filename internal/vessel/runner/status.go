package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// Status prints the slot read-only: the phase (idle when empty), the execution, drained, contact
// lost since, awaiting_credential, termination_unconfirmed and a stopped discovery.
func Status(stateDir string, w io.Writer) error {
	st, ok, err := record.Read(stateDir)
	if err != nil {
		fmt.Fprintln(w, "slot: UNREADABLE (", err, "); the runner refuses to start; see resolve")
		return err
	}
	phase := "idle"
	if ok {
		phase = st.Phase
	}
	fmt.Fprintln(w, "slot:", phase, st.ExecutionID)
	if record.Draining(stateDir) {
		if st.StepRunning() {
			fmt.Fprintln(w, "drain: requested; a step process runs")
		} else {
			fmt.Fprintln(w, "drain: drained")
		}
	}
	if t := record.ContactLost(stateDir); !t.IsZero() {
		fmt.Fprintln(w, "contact lost since", t.UTC().Format(time.RFC3339))
	}
	if _, err := os.Stat(filepath.Join(stateDir, awaitingFlag)); err == nil {
		fmt.Fprintln(w, "awaiting_credential")
	}
	conns, _ := filepath.Glob(filepath.Join(stateDir, "connections", "*", "config.json"))
	for _, p := range conns {
		var k Conn
		if b, err := os.ReadFile(p); err == nil && wire.Decode(b, &k) == nil {
			fmt.Fprintln(w, "connection", filepath.Base(filepath.Dir(p)), "runner", k.RunnerID, "token expires", k.TokenExpiry.UTC().Format(time.RFC3339))
		}
	}
	if st.TerminationUnconfirmed {
		fmt.Fprintln(w, "termination_unconfirmed: the slot is held until resolve")
	}
	if st.Blocked != "" {
		fmt.Fprintln(w, "discovery stopped:", st.Blocked)
	}
	return nil
}
