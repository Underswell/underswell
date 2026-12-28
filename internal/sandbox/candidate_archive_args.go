package sandbox

import "errors"

// CandidateArchiveArgs are the archive container's arguments.
func CandidateArchiveArgs(s CandidateArchiveSpec, check MountChecker) ([]string, error) {
	switch {
	case !readIDPattern.MatchString(s.ArchiveID):
		return nil, errors.New("the archive id is not a lower-case UUID")
	case !ValidInstance(s.Instance) || s.Image == "" || !commitPattern.MatchString(s.Commit):
		return nil, errors.New("archive: a bad instance, no image or not a full commit id")
	}
	if err := check.Check(Mount{Source: s.Volume, Target: CandidateDir, Volume: true, ReadOnly: true}); err != nil {
		return nil, err
	}
	return []string{
		"run", "--rm", "--name=uw-vessel-archive-" + s.ArchiveID, "--label=uw.role=" + RoleVesselArchive, "--label=" + LabelInstance + "=" + s.Instance,
		"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--network=none", "--init",
		"--cpus=" + cpus, "--memory=" + memory, "--memory-swap=" + memory, "--pids-limit=" + pidsLimit,
		"--user=" + SandboxUser, tmpfsFlag(HelperTmpfsBytes), "--env=HOME=/tmp", "--env=GIT_CONFIG_NOSYSTEM=1",
		"--volume=" + s.Volume + ":" + CandidateDir + ":ro,nocopy", "--workdir=/tmp",
		"--entrypoint=sh", s.Image, "-c", candidateArchiveScript, "sh", s.Commit,
	}, nil
}
