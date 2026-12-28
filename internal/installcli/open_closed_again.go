package installcli

// A closed project that the switch to an open one left aside is made the active one again by "project open NAME": its
// registration and its volume are as they were, so nothing is seeded.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"underswell/internal/projectname"
)

// savedClosed is the closed registration of name: the active one, or the one that was left aside. A name with images
// is an open project's and has none.
func savedClosed(ctx context.Context, env Env, name string) (Registration, bool, error) {
	none := Registration{}
	if projectname.Check(name) != nil {
		return none, false, nil
	}
	project, found, err := LoadRegistration(env.StateDir)
	if err != nil {
		return none, false, err
	}
	if !found || project.Name != name {
		rec, _, err := loadOpenRecord(env, name)
		if err != nil || rec.Project == nil {
			return none, false, err
		}
		project = *rec.Project
	}
	if project.Open != "" || project.Name != name {
		return none, false, nil
	}
	had, err := openImagesOf(ctx, env, name)
	return project, err == nil && len(had) == 0, err
}

// closedName says whether name is a closed project that is registered or was left aside.
func closedName(env Env, name string) (bool, error) {
	if project, found, err := LoadRegistration(env.StateDir); err != nil || (found && project.Name == name && project.Open == "") {
		return err == nil, err
	}
	if projectname.Check(name) != nil {
		return false, nil
	}
	rec, _, err := loadOpenRecord(env, name)
	return err == nil && rec.Project != nil && rec.Project.Open == "", err
}

// openClosed is "project open" of a closed project; done false: name is none, and nothing was done.
func openClosed(ctx context.Context, std IO, env Env, name string) (done bool, err error) {
	project, found, err := savedClosed(ctx, env, name)
	if err != nil || !found {
		return false, err
	}
	if err := errors.Join(project.Check(), env.Images.Check()); err != nil {
		return true, err
	}
	if folder, err := resolveFolder(env, project.Folder); err != nil || folder != project.Folder {
		return true, fmt.Errorf("the folder of %s is not where it was (%s); nothing was changed", name, project.Folder)
	}
	if ready, err := installed(ctx, env); err != nil {
		return true, err
	} else if !ready {
		return true, errors.New("the installation is not finished: run underswell up first")
	}
	volume := recipe{project: project, image: env.Images.helperImage()}
	// Asked first: a run would make a missing volume.
	res, err := env.Runner.Run(ctx, volume.inspect())
	if err != nil {
		return true, err
	}
	present, err := inspectPresence("volume", project.Volume(), res)
	if err != nil {
		return true, err
	}
	if present {
		res, err = env.Runner.Run(ctx, volume.gitRead("cat-file", "-e", project.BaseCommit+"^{commit}"))
		if err != nil {
			return true, err
		}
		present = res.Exit == 0
	}
	if !present {
		return true, fmt.Errorf("the volume %s does not hold the project's commit %s; nothing was changed", project.Volume(), project.BaseCommit)
	}
	unlock, err := holdWizardLock(env.StateDir, false)
	if err != nil {
		return true, err
	}
	defer unlock()
	return true, openSwitch(ctx, std, env, project)
}

// projectOpen is "project open NAME": a closed project that was left aside is opened as it is, every other name by the
// open mode's job.
func projectOpen(ctx context.Context, std IO, env Env, c Command) error {
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	if done, err := openClosed(ctx, std, env, c.Project); done || err != nil {
		return err
	}
	return projectRun(ctx, std, env, c)
}

// closedAside is the name of the closed project that was left aside for the active one, "" when there is none.
func closedAside(env Env, active string) (string, error) {
	paths, err := filepath.Glob(filepath.Join(openRecordDir(env), "*.json"))
	slices.Sort(paths)
	for _, path := range paths {
		name := filepath.Base(path)
		name = name[:len(name)-len(".json")]
		rec, _, rerr := loadOpenRecord(env, name)
		if rerr != nil {
			return "", rerr
		}
		if rec.Project != nil && rec.Project.Open == "" && name != active {
			return name, nil
		}
	}
	return "", err
}
