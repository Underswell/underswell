package executor

import (
	"os"
	"path/filepath"
	"strings"
)

// executable on Windows is an existing regular file whose extension is .exe in any letter case.
// Permission bits carry no meaning there, and no PATHEXT or shell association is consulted.
func executable(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(p), ".exe")
}
