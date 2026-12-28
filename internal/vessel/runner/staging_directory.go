package runner

import (
	"io/fs"
	"os"
)

func isPrivateStagingDirectory(info fs.FileInfo) bool {
	uid, _, ok := fileOwner(info)
	return ok && info.Mode() == fs.ModeDir|0o700 && int(uid) == os.Geteuid()
}
