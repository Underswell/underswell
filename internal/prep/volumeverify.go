package prep

import (
	"context"
	"errors"
	"slices"
	"strings"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// StaleVolume is a check's confirmed finding that the recorded volume is not what the record says: gone, relabelled, holding
// other content or holding a cache the sandbox may not read. Any other error of a check says nothing about the volume.
type StaleVolume struct{ Why string }

func (s *StaleVolume) Error() string { return "the recorded cache volume is stale: " + s.Why }

// CacheOwner are the labels a cache volume of project and key must read to be this installation's.
func CacheOwner(project, key, instance string) map[string]string {
	return map[string]string{LabelDeps: key, LabelProject: project, sandbox.LabelInstance: instance}
}

// VerifyVolume is the check of a recorded preparation before any use, by the engine and by the verifier: the recorded name
// is a generation of the project's cache volume for the key, that exact volume carries the key, the project and the
// installation, and only then are its files read, by the image, for the record's content digest. A volume that is gone,
// relabelled, changed or unreadable as a cache is a *StaleVolume; a name that is no generation, or a read that failed, is an
// error that is not.
func VerifyVolume(ctx context.Context, d sandbox.Docker, rec evidence.DependencyPreparation, project, instance, image string, l sandbox.Limits) error {
	if instance == "" || !IsGeneration(project, rec.Key, rec.Volume) {
		return errors.New("prep: the volume " + rec.Volume + " is no generation of the cache volume of project " + project + " and key " + rec.Key + " for this installation")
	}
	have, absent, err := VolumeLabels(ctx, d, rec.Volume)
	switch {
	case err != nil:
		return err
	case absent:
		return &StaleVolume{"it is gone"}
	case !LabelsHold(have, CacheOwner(project, rec.Key, instance)):
		return &StaleVolume{"its labels are not this key's, project's and installation's"}
	}
	content, es, dirs, err := volumeRead(ctx, d, rec.Volume, rec.Key, image, l)
	var bad *InvalidCache
	switch {
	case errors.As(err, &bad):
		return &StaleVolume{"its files are no cache the sandbox may read: " + bad.Msg}
	case err != nil:
		return err
	case content != rec.ContentDigest:
		return &StaleVolume{"it holds content " + content + ", not the record's " + rec.ContentDigest}
	}
	if m := missingMount(DepMountsOf(rec), rec.Volume, es, dirs); m != "" {
		return &StaleVolume{"it lacks the directory " + m + ", which the sandbox mounts"}
	}
	return nil
}

// missingMount is the first subpath of volume among ms (the mounts of DepMounts, of a record or of the inputs in use) that is no
// directory of the listing, or "" when none: the content digest holds regular files only, so a cache with no mounted directory
// has the digest of one whose directory is empty. A directory is there when the listing names it or names a file below it.
func missingMount(ms []sandbox.DepMount, volume string, es []Entry, dirs []string) string {
	for _, m := range ms {
		if m.Volume != volume {
			continue
		}
		if !slices.Contains(dirs, m.Subpath) && !slices.ContainsFunc(es, func(e Entry) bool { return strings.HasPrefix(e.Path, m.Subpath+"/") }) {
			return m.Subpath
		}
	}
	return ""
}
