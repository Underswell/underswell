package runner

import (
	"os"
	"runtime"
)

// archiveRegularModeMatches is the default replay mode comparison: found is the full mode (type bits
// included) of the entry already in place, want the mode the member is created with. On Windows a
// fresh 0644 or 0755 member is created writable and reads back as 0666, so only 0666 matches, and
// only for those; elsewhere (Linux, Darwin) the full modes must be equal.
func archiveRegularModeMatches(found, want os.FileMode) bool {
	if runtime.GOOS == "windows" {
		return found == 0o666 && (want == 0o644 || want == 0o755)
	}
	return found == want
}
