package installcli

import (
	"os"
	"path/filepath"
)

// quietRecorded: while the state directory holds this file, the server looks for no new version.
func quietRecorded(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "no-new-version"))
	return err == nil
}
