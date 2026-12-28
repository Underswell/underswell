package tdd

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// SwiftBinding is what the server knows when it reads a stored stream: the execution's workspace root, the Testing
// Library version and target platform of the approved environment row, and the stored times of the run.
type SwiftBinding struct {
	Root, Library, Platform string
	From, To                time.Time // assigned_at and stored_at
}

const swiftSlack = 60 // seconds either side of the run (section 2.7 item 4)

// BindSwiftStream checks a decoded stream against its binding: every test has a _filePath inside the workspace, every event has an
// instant in [From-60s, To+60s], and runStarted names exactly the approved library version and target platform.
func BindSwiftStream(run SwiftRun, b SwiftBinding) error {
	if b.Root == "" {
		return fmt.Errorf("no workspace root")
	}
	for _, t := range run.Tests {
		if t.File == "" {
			return fmt.Errorf("test %s has no _filePath", t.ID)
		}
		if path.Clean(t.File) != t.File || !strings.HasPrefix(t.File, b.Root+"/") {
			return fmt.Errorf("test %s has _filePath %q outside the workspace %s", t.ID, t.File, b.Root)
		}
	}
	lo, hi := float64(b.From.UnixNano())/1e9-swiftSlack, float64(b.To.UnixNano())/1e9+swiftSlack
	for _, e := range run.Events {
		if e.At < lo || e.At > hi {
			return fmt.Errorf("%s has no instant, or one outside the run window", e.Kind)
		}
	}
	want := map[string]string{"Testing Library Version: ": b.Library, "Target Platform: ": b.Platform}
	got := map[string]int{}
	for _, e := range run.Events {
		for _, text := range e.Texts {
			for prefix, v := range want {
				if e.Kind == "runStarted" && strings.HasPrefix(text, prefix) {
					got[prefix]++
					if text != prefix+v {
						return fmt.Errorf("runStarted says %q, the approved row says %q", text, prefix+v)
					}
				}
			}
		}
	}
	for prefix := range want {
		if got[prefix] != 1 {
			return fmt.Errorf("runStarted has %d %q lines, not 1", got[prefix], prefix)
		}
	}
	return nil
}
