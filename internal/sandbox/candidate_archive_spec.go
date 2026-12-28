package sandbox

// The UW Vessel candidate archive (UW Vessel C1 V10): the snapshot producer's stream of a settled
// phase commit, made at job creation in one single-use container: a clone of the phase's transfer or
// landing repository (mounted read-only, the only mount), a detached checkout of the commit, .git
// removed, tar -c on stdout. No network, no capability, read-only root.

const (
	// CandidateDir is where the archive container mounts the phase's volume, read-only.
	CandidateDir = "/candidate"

	// RoleVesselArchive is the role label value of an archive container.
	RoleVesselArchive = "vessel-archive"
)

// CandidateArchiveSpec is one archive: a fresh id, the engine's instance, the sandbox image, the
// phase's transfer or landing volume and the settled commit.
type CandidateArchiveSpec struct {
	ArchiveID, Instance, Image, Volume, Commit string
}

// candidateArchiveScript clones without hooks, checks out the commit, removes .git and streams the
// tree; every git message goes to stderr, only the tar stream to stdout. The commit is $1, a full hex
// id (CandidateArchiveArgs refuses anything else), checked out as "<commit> --": the image's Git
// 2.39.5 refuses --end-of-options in checkout.
const candidateArchiveScript = "set -eu; git -c core.hooksPath=/dev/null clone --quiet --no-local --no-checkout --no-recurse-submodules " +
	CandidateDir + "/commit.git /tmp/c 1>&2; cd /tmp/c; git -c core.hooksPath=/dev/null checkout --quiet --detach --no-recurse-submodules " +
	"$1 -- 1>&2; rm -rf /tmp/c/.git; tar -c -f - -C /tmp/c ."
