package sandbox

import "strconv"

const (
	// DataTmpfsPath is where the database-running containers, the sandbox and the verifier, get their
	// data tmpfs: the PROPOSED layout (confirmed). The path, the option set and the limit below are
	// the one candidate M3 measures; none of them is approved by name, which only the project owner
	// does, with the measured number and the image digest.
	DataTmpfsPath = "/var/lib/uw-pgdata"

	// DataTmpfsBytes is the PROPOSED working limit of that tmpfs: 384 MiB, 402653184 bytes. Like
	// ToolTmpfsBytes it is a configured limit, never a measured use; no agent raises it or switches to
	// a volume.
	DataTmpfsBytes = 384 << 20
)

// dataTmpfsFlag is the data tmpfs flag of the given size in bytes, a whole number of MiB: noexec,
// because the directory holds database files only (PostgreSQL's executables stay on the image and
// the Go toolchain runs its binaries from the exec /tmp).
func dataTmpfsFlag(bytes int) string {
	return "--tmpfs=" + DataTmpfsPath + ":rw,noexec,nosuid,nodev,size=" + strconv.Itoa(bytes>>20) + "m,mode=1777"
}

// dataTmpfsFlags is the data tmpfs of hardeningFlags: one flag, or none for a zero size, so that
// every container that runs no database carries no data mount.
func dataTmpfsFlags(bytes int) []string {
	if bytes <= 0 {
		return nil
	}
	return []string{dataTmpfsFlag(bytes)}
}
