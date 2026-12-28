package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/wire"
)

// stageJobDirectory returns the empty job-owned stage of id under incoming,
// creating it as the job account when absent. Nothing is ever removed.
func (r *Runner) stageJobDirectory(id string) (string, error) {
	if !wire.IsUUID(id) {
		return "", errors.New("runner: refusing to stage a malformed execution id")
	}
	setup := filepath.Join(r.Cfg.DataRoot, "setup")
	incoming := filepath.Join(r.Cfg.DataRoot, "incoming")
	bootstrap := filepath.Join(setup, "bootstrap")
	if _, err := executor.PairForRole(r.Cfg.Role); err != nil {
		return "", err
	}
	stage := filepath.Join(incoming, id)
	var job uint32
	closeAll := func() error {
		return errors.Join(
			r.revokeWorkspaceSearch(setup, workspaceACLCommand),
			r.revokeIncomingGrant(incoming, workspaceACLCommand))
	}
	choose := func() (string, error) {
		uid, err := r.jobWorkspaceUID()
		if err != nil {
			return "", err
		}
		job = uid
		if err := checkStageBootstrap(r.Cfg.DataRoot, bootstrap, uid); err != nil {
			return "", err
		}
		f, err := os.Open(incoming)
		if err != nil {
			return "", fmt.Errorf("runner: cannot open the incoming directory: %w", err)
		}
		names, err := f.Readdirnames(-1)
		err = errors.Join(err, f.Close())
		if err != nil {
			return "", fmt.Errorf("runner: cannot read the incoming directory: %w", err)
		}
		found, err := r.onlyJobStage(id, names)
		if err != nil {
			return "", err
		}
		if found {
			return stage, nil
		}
		err = r.stageByHelper(workspaceACLCommand, incoming, id)
		if err != nil {
			return "", err
		}
		return stage, nil
	}
	check := func(p string) error {
		if err := r.checkJobWorkspace(p, job, workspaceACLCommand); err != nil {
			return err
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return fmt.Errorf("runner: cannot read the job stage: %w", err)
		}
		if len(entries) != 0 {
			return errors.New("runner: the job stage is not empty")
		}
		return nil
	}
	return r.checkedJobStage(closeAll, choose, check)
}

// stageByHelper asks the helper's stage verb, as the job account of the role, to create incoming/id inside
// the staging grants of the role; the grants are revoked and read back whatever the helper answers.
func (r *Runner) stageByHelper(command func(string, ...string) ([]byte, error), incoming, id string) error {
	pair, err := executor.PairForRole(r.Cfg.Role)
	if err != nil {
		return err
	}
	return r.withStagingGrants(command, func() error {
		_, err := command("/usr/bin/sudo", stageArgs(pair.Job, incoming, id)...)
		return err
	})
}

func checkStageBootstrap(dataRoot, bootstrap string, uid uint32) error {
	ri, err := os.Lstat(dataRoot)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the data root: %w", err)
	}
	_, rootDev, ok := fileOwner(ri)
	if !ok || !ri.Mode().IsDir() {
		return errors.New("runner: the data root is not a directory")
	}
	bi, err := os.Lstat(bootstrap)
	if err != nil {
		return fmt.Errorf("runner: cannot inspect the job bootstrap: %w", err)
	}
	bootUID, bootDev, ok := fileOwner(bi)
	if !ok || bi.Mode() != fs.ModeDir|0o700 || bootUID != uid || bootDev != rootDev {
		return errors.New("runner: the job bootstrap is not a private directory of the job account")
	}
	return nil
}
