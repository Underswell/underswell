package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNoCandidateVolume: the phase has neither a transfer nor a landing volume any more.
var ErrNoCandidateVolume = errors.New("archive: the phase's transfer and landing volumes are gone")

// CandidateArchiver makes candidate archives; the composition root fills it with the real Docker,
// the mount checker, the sandbox image, the engine's instance and the input cap.
type CandidateArchiver struct {
	Docker          Docker
	Check           MountChecker
	Image, Instance string
	Cap             int
}

// Archive picks the phase's transfer volume, else its landing volume (the first that exists, read
// with docker volume inspect, never creating one) and returns the archive of commit from it.
func (a CandidateArchiver) Archive(ctx context.Context, attemptID, commit string) ([]byte, error) {
	if !attemptIDPattern.MatchString(attemptID) {
		return nil, errors.New("archive: not an attempt id")
	}
	volume := ""
	for _, v := range []string{TransferVolume(attemptID), LandingVolume(attemptID)} {
		r, err := a.Docker.Run(ctx, nil, "volume", "inspect", v)
		if err == nil && r.ExitCode == 0 {
			volume = v
			break
		}
		if volumeAbsent(r, v) {
			continue // This volume is gone; try the next
		}
		if err == nil {
			err = fmt.Errorf("archive: docker volume inspect %s exited %d: %.512s", v, r.ExitCode, r.Stderr)
		}
		return nil, err
	}
	if volume == "" {
		return nil, ErrNoCandidateVolume
	}
	id, err := randomUUID()
	if err != nil {
		return nil, err
	}
	args, err := CandidateArchiveArgs(CandidateArchiveSpec{ArchiveID: id, Instance: a.Instance, Image: a.Image, Volume: volume, Commit: commit}, a.Check)
	if err != nil {
		return nil, err
	}
	out, err := a.Docker.RunCapped(ctx, nil, a.Cap, args...)
	switch {
	case err != nil:
		return nil, err
	case out.ExitCode != 0:
		return nil, fmt.Errorf("archive: the container exited %d: %.512s", out.ExitCode, out.Stderr)
	case out.StdoutTotal > int64(a.Cap):
		return nil, fmt.Errorf("archive: %d bytes, above the input cap of %d", out.StdoutTotal, a.Cap)
	}
	return out.Stdout, nil
}

// volumeAbsent: docker volume inspect answered that v does not exist. CLI.Run returns that as a
// nonzero ExitCode with an error and Docker's "Error response from daemon: get <v>: no such volume" on
// stderr; any other answer is a failure, not an absent volume.
func volumeAbsent(r Result, v string) bool {
	return r.ExitCode > 0 && strings.Contains(r.Stderr, v+": no such volume")
}
