package sandbox

import (
	"fmt"
	"regexp"
)

// The verifier container of step 3: one per verification, from the uw-sandbox image by the digest
// the attempt recorded, as user 10004 with no shared group, with the candidate snapshot read-only
// at /work as its only mount, no network and no tool server. The observer re-run is done in it
// through ExecBounded.

const (
	// VerifierUser is the verifier UID, with its own group: no socket is shared, so it is not in the
	// shared group 10100.
	VerifierUser = "10004:10004"

	// LabelRole is the role label every container of the engine carries.
	LabelRole = "uw.role"
)

// imageDigestPattern is the image id docker inspect reports ({{.Image}}): the digest of the image.
var imageDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// VerifierContainer is the name of the attempt's verifier container.
func VerifierContainer(attemptID string) string { return "uw-" + attemptID + "-verifier" }

// VerifierArgs are the docker arguments that start the verifier container of attemptID from the
// image digest image (the one the attempt's sandbox ran).
func VerifierArgs(attemptID, image string, check MountChecker) ([]string, error) {
	if !attemptIDPattern.MatchString(attemptID) {
		return nil, fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", attemptID)
	}
	if !imageDigestPattern.MatchString(image) {
		return nil, fmt.Errorf("verifier image %q is not an image digest sha256:<64 hex>", image)
	}
	volume := SnapshotVolume(attemptID)
	if err := check.Check(Mount{Source: volume, Target: WorkDir, Volume: true, ReadOnly: true}); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--detach", "--name=" + VerifierContainer(attemptID)},
		toolFlags(), // the installation's limits, as the sandbox
		[]string{
			"--label=" + LabelSnapshot + "=" + attemptID,
			"--label=" + LabelRole + "=verifier",
			"--user=" + VerifierUser,
			"--volume=" + volume + ":" + WorkDir + ":ro",
		},
		[]string{"--entrypoint=sleep", image, "infinity"},
	), nil
}
