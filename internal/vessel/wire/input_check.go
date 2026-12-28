package wire

import (
	"errors"
	"fmt"
)

func (s Step) check(expected map[string]bool) error {
	if len(s.Argv) == 0 || s.Argv[0] == "" {
		return errors.New("empty argv")
	}
	if s.Cwd != "" && !RelPath(s.Cwd) {
		return errors.New("cwd must be a clean path inside the workspace")
	}
	for k := range s.Env {
		if !envKeyRE.MatchString(k) || ReservedEnv(k) {
			return fmt.Errorf("variable %q is malformed or reserved", k)
		}
	}
	if s.StdoutArtifact != "" && !expected[s.StdoutArtifact] {
		return errors.New("its stdout artifact is not an expected artifact")
	}
	return nil
}

func checkInputs(inputs []Input) error {
	names := map[string]bool{}
	for _, in := range inputs {
		if !IsName(in.Name) || names[in.Name] {
			return fmt.Errorf("vessel: bad or repeated input name %q", in.Name)
		}
		names[in.Name] = true
		switch {
		case !IsSHA256(in.ArchiveSHA256) || in.Size < 0 || in.Size > MaxInputBytes:
			return fmt.Errorf("vessel: input %s needs its sha256 and a size within the cap", in.Name)
		case in.Kind == "file" && (in.Size > MaxFileInputBytes || in.AttemptID != "" || in.Commit != ""):
			return fmt.Errorf("vessel: file input %s is too large or names a commit", in.Name)
		case in.Kind == "candidate" && (!IsUUID(in.AttemptID) || !IsCommit(in.Commit) || !IsContentDigest(in.ContentDigest)):
			return fmt.Errorf("vessel: candidate input %s needs its attempt, commit and content digest", in.Name)
		case in.Kind != "file" && in.Kind != "candidate":
			return fmt.Errorf("vessel: input %s has kind %q", in.Name, in.Kind)
		}
	}
	return nil
}
