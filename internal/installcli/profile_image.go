package installcli

import (
	"strings"

	"underswell/internal/sandbox"
)

// profilePull is where the release's registry serves an approved profile image: the repository of the table's
// sandbox image, by the approved Id (a containerd image store pushes an image under its Id). It still reads the
// sandbox entry: an old release's saved profile line names that repository.
func (m Images) profilePull(p sandbox.ProfileImage) string {
	return m.Sandbox[:strings.LastIndex(m.Sandbox, "@")] + "@" + p.ID
}

// helperImage is the image the recipe's helper containers run in (the project volume's seed, read-back, sync import and
// move of the ref) and the server's default image slot: the table's uw-core image, by digest (after C). The tip read of
// project sync (uw-deliver), the delivery and the backup stay in the application image, which has that tool. The
// table's sandbox entry is kept for the old layouts and is removed by a later package.
func (m Images) helperImage() string { return m.Core }

// serverSandbox is the image the server runs in its default image slot: always the helper image. A language profile
// is retired: a profile left in m, or a selection saved by an older release, never picks it.
func (m Images) serverSandbox() string { return m.helperImage() }
