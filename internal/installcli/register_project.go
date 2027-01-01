package installcli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
)

// registerProject is projectAdd up to the registration record: the setup wizard applies a request with it (design
// section 5). An empty name is the folder's base name.
func registerProject(ctx context.Context, std IO, env Env, name, dir string, look ...func() error) (Registration, error) {
	none := Registration{}
	folder, err := filepath.Abs(dir)
	if err != nil {
		return none, err
	}
	if name == "" {
		name = filepath.Base(folder)
	}
	if err := CheckName(name); err != nil {
		return none, fmt.Errorf("%w; give a NAME: underswell project add NAME FOLDER", err)
	}
	if err := env.Images.Check(); err != nil {
		return none, err
	}
	old, found, err := LoadRegistration(env.StateDir)
	if err != nil {
		return none, err
	}
	resolved, unresolved := resolveFolder(env, folder)
	if found && (old.Name != name || old.Folder != folder && (unresolved != nil || old.Folder != resolved)) {
		return none, typedRefusal("other_project", fmt.Errorf("the project %s (%s) is already registered; this build keeps one project", old.Name, old.Folder))
	}
	if err := requireDaemon(ctx, env); err != nil {
		return none, err
	}
	if done, err := installed(ctx, env); err != nil {
		return none, err
	} else if !done {
		return none, errors.New("the installation is not finished: run underswell up first")
	}
	for _, l := range look { // after the daemon rule, before anything is seeded or recorded
		if err := l(); err != nil {
			return none, err
		}
	}
	project := old
	if !found {
		if unresolved != nil {
			return none, unresolved
		}
		folder = resolved
		if project, err = seedProject(ctx, std, env, name, folder, false); err != nil {
			return none, err
		}
		if err := SaveRegistration(env.StateDir, project); err != nil {
			return none, err
		}
		fmt.Fprintln(std.Stdout, "registered:", project.Name, project.Ref, project.BaseCommit, project.Folder)
	}
	return project, nil
}

// seedProject reads the folder and seeds the project's new volume from its Git.
func seedProject(ctx context.Context, std IO, env Env, name, folder string, open bool) (Registration, error) {
	none := Registration{}
	ref, commit, err := readFolder(ctx, env.Runner, folder, open)
	if err != nil {
		return none, err
	}
	project := Registration{Name: name, Ref: ref, BaseCommit: commit, Folder: folder}
	if err := project.Check(); err != nil {
		return none, err
	}
	if err := validated(ctx, env, project); err != nil {
		return none, err
	}
	volume := recipe{project: project, image: env.Images.helperImage()}
	note, err := seedSaying(ctx, env.Runner, volume)
	if err != nil {
		return none, err
	}
	if note != "" {
		fmt.Fprintln(std.Stdout, note)
	}
	return project, readBack(ctx, env.Runner, volume)
}
