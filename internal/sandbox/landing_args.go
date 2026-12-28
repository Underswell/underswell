package sandbox

import (
	"errors"
	"fmt"
)

// The landing candidate's retention: the final attempt's accepted commit, copied with git's
// transport from its worktree into an engine-owned bare object volume before that worktree is
// destroyed. The volume holds only the engine's pinned ref. Only a Docker named volume holds
// candidate content; no host path does. It is the transfer's mechanism at its own name, label and
// mount point.

const (
	// LabelLanding marks the landing volume with its final attempt. The volume carries no attempt
	// or transfer label, so neither the attempt's teardown nor the transfer cleanup removes it.
	LabelLanding = "uw.landing"

	// LandingDir is where the one-shot containers mount the landing volume (/candidate).
	LandingDir = "/candidate"

	// LandingRepo is the bare repository inside the landing volume.
	LandingRepo = LandingDir + "/commit.git"
)

// LandingSpec names the objects of the landing volume out of one final attempt.
type LandingSpec struct {
	Attempt    string
	Image      string
	Volume     string // uw-<attempt>-landing, labelled uw.landing=<attempt>
	SourceWork string // the final attempt's worktree, the copy's source
}

// NewLandingSpec derives the landing volume's names from the final attempt's id.
func NewLandingSpec(attempt, image string) LandingSpec {
	return LandingSpec{
		Attempt:    attempt,
		Image:      image,
		Volume:     LandingVolume(attempt),
		SourceWork: NewSpec(attempt, image).WorkVolume,
	}
}

// LandingVolume is the name of the landing volume out of the final attempt.
func LandingVolume(attempt string) string { return "uw-" + attempt + "-landing" }

// CopyContainer is the name of the one-shot object-copy container.
func (s LandingSpec) CopyContainer() string { return "uw-" + s.Attempt + "-landing-copy" }

// VolumeCreateArgs create the landing volume with its own label and no other.
func (s LandingSpec) VolumeCreateArgs() []string {
	return []string{"volume", "create", "--label=" + LabelLanding + "=" + s.Attempt, s.Volume}
}

func (s LandingSpec) validate(check MountChecker) error {
	if !attemptIDPattern.MatchString(s.Attempt) {
		return fmt.Errorf("final attempt id %q is not a plain lower-case name of 4 to 40 characters", s.Attempt)
	}
	if s.Image == "" {
		return errors.New("sandbox image is empty")
	}
	for _, m := range []Mount{
		{Source: s.Volume, Target: LandingDir, Volume: true},
		{Source: s.SourceWork, Target: WorkDir, Volume: true, ReadOnly: true},
	} {
		if err := check.Check(m); err != nil {
			return err
		}
	}
	return nil
}

// LandingPrepareArgs are the arguments of the one-shot container that prepares the landing volume
// with CHOWN only, the landing volume as its one mount.
func LandingPrepareArgs(s LandingSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return objectPrepareArgs(s.Attempt, s.Image, s.Volume, LandingDir, "landing"), nil
}

// LandingCopyArgs are the arguments of the one-shot object-copy container out of the final
// attempt's worktree (read-only) into the landing volume (nocopy).
func LandingCopyArgs(s LandingSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return objectCopyArgs(s.Attempt, s.Image, s.CopyContainer(), s.SourceWork, s.Volume, LandingDir, "landing"), nil
}
