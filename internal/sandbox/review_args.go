package sandbox

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// The single-use review container, copying the pattern: it collects one final candidate's review
// diff from the attempt's landing volume, mounted read-only at ReviewDir. It carries no attempt
// label, so the attempt's orphan cleanup never sees it: it is scoped by uw.role=review-read and
// uw.instance=<the engine's --instance>.

const (
	// ReviewDir is where the review container mounts the landing volume, read-only and nocopy.
	ReviewDir = "/objects"

	// ReviewTimeout bounds the whole collection (20 s).
	ReviewTimeout = 20 * time.Second

	// ReviewOutputCap is the most the engine keeps of each stream: the review diff cap
	// (storage.ReviewDiffCap). Past it the review is incomplete.
	ReviewOutputCap = 256 * 1024

	// ReviewMissingBaseExit is the script's own exit when the base commit is not in the volume.
	ReviewMissingBaseExit = 3

	// RoleReviewRead is the role label value of a review container.
	RoleReviewRead = "review-read"
)

// ReviewRepo is the landing repository as the review container sees it.
var ReviewRepo = ReviewDir + strings.TrimPrefix(LandingRepo, LandingDir)

// ReviewScript is the review container's fixed command, run by sh with the two commits as $1 (the
// recorded base) and $2 (the final commit): check the base, then exec the approved diff command,
// unchanged.
const ReviewScript = `git cat-file -e "$1^{commit}" || exit 3; ` +
	`exec git -c core.hooksPath=/dev/null -c core.fsmonitor=false --no-pager diff --binary --full-index --no-renames --no-color --no-ext-diff --no-textconv "$1" "$2" --`

// IsReviewContainer says whether name is exactly a review container's name, uw-<attempt>-review.
func IsReviewContainer(name string) bool {
	attempt, ok := strings.CutPrefix(name, "uw-")
	if !ok {
		return false
	}
	attempt, ok = strings.CutSuffix(attempt, "-review")
	return ok && readIDPattern.MatchString(attempt)
}

// ReviewSpec is one collection's immutable binding: two 40-hex commits from the engine's own
// records.
type ReviewSpec struct {
	Attempt  string
	Instance string // the engine's --instance
	Image    string
	Base     string // the task's recorded base
	Final    string // the attempt's final commit
}

// ContainerName is the review container's name, uw-<attempt>-review.
func (s ReviewSpec) ContainerName() string { return "uw-" + s.Attempt + "-review" }

func (s ReviewSpec) validate(check MountChecker) error {
	switch {
	case !readIDPattern.MatchString(s.Attempt):
		return fmt.Errorf("attempt id %q is not a lower-case UUID", s.Attempt)
	case !ValidInstance(s.Instance):
		return fmt.Errorf("engine instance %q cannot be a label value", s.Instance)
	case s.Image == "":
		return errors.New("sandbox image is empty")
	case !commitPattern.MatchString(s.Base):
		return fmt.Errorf("base %q is not a 40-character commit digest", s.Base)
	case !commitPattern.MatchString(s.Final):
		return fmt.Errorf("final commit %q is not a 40-character commit digest", s.Final)
	}
	return check.Check(Mount{Source: LandingVolume(s.Attempt), Target: ReviewDir, Volume: true, ReadOnly: true})
}

// ReviewArgs are the review container's arguments: the read container with these changes only (its
// name and role, the landing volume at /objects, the fixed git environment, sh and the script).
func ReviewArgs(s ReviewSpec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	args := []string{
		"run", "--name=" + s.ContainerName(), "--label=uw.role=" + RoleReviewRead, "--label=" + LabelInstance + "=" + s.Instance,
		"--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--network=none", "--init",
		"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
		"--user=" + SandboxUser,
		tmpfsFlag(HelperTmpfsBytes),
	}
	for _, kv := range reviewEnv {
		args = append(args, "--env="+kv)
	}
	return append(args,
		"--env=GIT_DIR="+ReviewRepo,
		"--volume="+LandingVolume(s.Attempt)+":"+ReviewDir+":ro,nocopy",
		"--workdir=/tmp", "--entrypoint=/bin/sh",
		s.Image,
		"-c", ReviewScript, "uw-review", s.Base, s.Final,
	), nil
}

// reviewEnv is the review container's fixed git environment, besides GIT_DIR: no system or global
// configuration, no home, and attributes read from the empty tree only, so a .gitattributes in the
// candidate's commits cannot turn the diff binary. GIT_ATTR_SOURCE holds that property for a git
// that implements it (2.41 on). A git that does not (the image's 2.39.5 ignores the variable) is
// covered elsewhere: it does not read tree attributes in a bare repository, and the C16B row of the
// tools group, which reviews in the approved image itself, is the proof that it still does not.
var reviewEnv = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "HOME=/nonexistent", "GIT_ATTR_SOURCE=" + emptyTreeID}

// emptyTreeID is git's empty tree (SHA-1).
const emptyTreeID = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
