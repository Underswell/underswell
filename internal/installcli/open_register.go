package installcli

// The registration of an open project (cut 2): after its job the project is registered like every other one, with
// the mark Open, and it becomes the installation's one active project. Each open project keeps its own record
// beside the active one, and its own volume, so that switching back loses nothing.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type openRecord struct {
	Folder  string
	MadeGit bool          // Underswell made the folder's .git
	Project *Registration `json:",omitempty"` // nil: not registered yet
}

var openSwitchWait = 10 * time.Second // between two looks for a running attempt

func openRecordDir(env Env) string { return filepath.Join(env.StateDir, "projects") }

func loadOpenRecord(env Env, name string) (rec openRecord, found bool, err error) {
	found, err = loadStrict(filepath.Join(openRecordDir(env), name+".json"), "the record of "+name, &rec)
	return rec, found, err
}

func saveOpenRecord(env Env, name string, rec openRecord) error {
	return writeWhole(openRecordDir(env), name+".json", rec)
}

// openRemember notes the folder of a project that is added, so that "project open NAME" finds it later. A name
// that another folder has is refused: the two would share the images and the volume.
func openRemember(env Env, name, folder string) error {
	resolved, err := resolveFolder(env, folder)
	if err != nil {
		return err
	}
	rec, found, err := loadOpenRecord(env, name)
	if err != nil {
		return err
	}
	taken := rec.Folder
	if !found {
		old, registered, err := LoadRegistration(env.StateDir)
		if err != nil {
			return err
		}
		if registered && old.Name == name {
			taken = old.Folder
		}
	}
	if taken != "" && taken != resolved {
		return fmt.Errorf("the name %s is the project of %s; nothing was changed; give another name: underswell project add --open NAME %s", name, taken, folder)
	}
	rec.Folder = resolved
	return saveOpenRecord(env, name, rec)
}

// openRegister ends "project add --open" and "project open": the project is registered and made the active one.
// A project that cannot be registered stays added and runs; the command fails and the user reads why.
func openRegister(ctx context.Context, std IO, env Env, name string) error {
	rec, found, err := loadOpenRecord(env, name)
	if err != nil {
		return err
	}
	if !found {
		return notRegistered{errors.New(name + " cannot be changed yet: there is no record of its folder; add it once more: underswell project add --open FOLDER")}
	}
	unlock, err := holdWizardLock(env.StateDir, false) // openFollow let go of it
	if err != nil {
		return err
	}
	defer unlock()
	project, err := openProjectRecord(ctx, std, env, name, rec)
	if err != nil {
		return notRegistered{fmt.Errorf("%s cannot be changed yet: %w\nthe project and its image are kept, and the active project is as before; after that: underswell project open %s", name, err, name)}
	}
	project.Open = name
	return openSwitch(ctx, std, env, project)
}

// notRegistered is a project that is there and runs and could not be registered: the user can go on talking.
type notRegistered struct{ error }

// openAdopt takes the volume that an earlier registration made and could not note, only when it holds, as a
// finished seed leaves it, this folder's commit or an earlier one of its history: it is then brought up to date,
// by a fast-forward only.
func openAdopt(ctx context.Context, std IO, env Env, name, folder string) (Registration, error) {
	none := Registration{}
	unlock, err := holdProject(env.StateDir, name)
	if err != nil {
		return none, err
	}
	defer unlock()
	ref, commit, err := readFolder(ctx, env.Runner, folder, true)
	if err != nil {
		return none, err
	}
	project := Registration{Name: name, Ref: ref, BaseCommit: commit, Folder: folder}
	volume := recipe{project: project, image: env.Images.helperImage()}
	labels, err := must(ctx, env.Runner, "read the labels of "+project.Volume(), volume.labels())
	if err == nil && strings.TrimSpace(labels.Stdout) != fmt.Sprintf(`{"uw.project":%q}`, name) {
		err = errors.New("its labels are not those of this project")
	}
	if err == nil {
		volume.project.BaseCommit, err = commitOf(ctx, env.Runner, "read the volume's commit", volume.tip())
	}
	if err == nil {
		err = readBack(ctx, env.Runner, volume)
	}
	if theirs := volume.project.BaseCommit; err == nil && theirs != commit {
		if _, behind := must(ctx, env.Runner, "see that the folder's commit continues the volume's", volume.ancestorCmd(theirs, commit)); behind != nil {
			err = behind
		} else if note, failed := importSaying(ctx, env, volume, theirs, commit); failed != nil {
			err = failed
		} else if _, err = must(ctx, env.Runner, "bring the volume up to date", volume.moveRef(theirs, commit)); err == nil && note != "" {
			fmt.Fprintln(std.Stdout, note)
		}
	}
	if err != nil {
		return none, fmt.Errorf("the volume %s is there and is not a copy of this folder's commit: %w; if it holds nothing that you need, remove it: docker volume rm %s", project.Volume(), err, project.Volume())
	}
	return project, nil
}

// openProjectRecord is the saved registration, or a new one: the folder's Git seeds the project's volume.
func openProjectRecord(ctx context.Context, std IO, env Env, name string, rec openRecord) (Registration, error) {
	if rec.Project != nil {
		return *rec.Project, nil
	}
	none := Registration{}
	if err := CheckName(name); err != nil {
		return none, fmt.Errorf("%w; give a NAME: underswell project add --open NAME %s", err, rec.Folder)
	}
	if err := env.Images.Check(); err != nil {
		return none, err
	}
	if err := openGit(ctx, std, env, name, &rec); err != nil {
		return none, err
	}
	project, err := seedProject(ctx, std, env, name, rec.Folder, true)
	if RefusalKind(err) == "volume_exists" {
		project, err = openAdopt(ctx, std, env, name, rec.Folder)
	}
	if err != nil {
		return none, err
	}
	project.Open = name
	rec.Project = &project
	return project, saveOpenRecord(env, name, rec)
}

// openSwitch saves project as the active one and starts the application. It waits while an attempt runs. The
// record of the project that was active is kept, and its volume is not touched.
func openSwitch(ctx context.Context, std IO, env Env, project Registration) error {
	old, found, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	if found && old != project {
		for said := false; ; said = true {
			res, err := must(ctx, env.Runner, "read the attempt containers", attemptsCmd())
			if err != nil {
				return err
			}
			// The containers of a turn of a project's job (uw-open-...) are of no task: the switch does not wait for
			// them.
			running := slices.DeleteFunc(strings.Fields(res.Stdout), func(n string) bool { return strings.HasPrefix(n, "uw-open-") })
			if len(running) == 0 {
				break
			}
			if !said {
				fmt.Fprintf(std.Stdout, "a task of %s is being worked on (%s): the switch to %s waits until it ends; Ctrl-C leaves %s active, and underswell project open %s asks again\n",
					old.Name, running[0], project.Name, old.Name, project.Name)
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("stopped while waiting; %s is still the active project", old.Name)
			case <-time.After(openSwitchWait):
			}
		}
	}
	// From here the active project changes: under the upgrade's lock, and with the record as it is now.
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	if old, found, err = LoadRegistration(env.StateDir); err != nil {
		return err
	}
	if env.Images, err = chooseRuntimes(ctx, std, env); err != nil {
		return err
	}
	if found && old.Name != project.Name {
		if err := keepAside(env, old); err != nil {
			return err
		}
	}
	if err := writeWhole(env.StateDir, recordName, project); err != nil {
		return err
	}
	fmt.Fprintln(std.Stdout, "registered:", project.Name, project.Ref, project.BaseCommit, project.Folder)
	err = startDatabase(ctx, env)
	if err == nil {
		err = startApp(ctx, std, env, project)
	}
	if err == nil || errors.As(err, new(deliveryError)) || !found || old.Name == project.Name {
		return err
	}
	// The new one does not run: the earlier one is the active project again.
	if back := writeWhole(env.StateDir, recordName, old); back != nil {
		return errors.Join(err, back)
	}
	if back := startApp(ctx, std, env, old); back != nil {
		return errors.Join(err, fmt.Errorf("%s is the active project again and could not be started: %w", old.Name, back))
	}
	return fmt.Errorf("%s could not be started, and %s is the active project again: %w", project.Name, old.Name, err)
}

// keepAside keeps the registration of the project that stops being the active one.
func keepAside(env Env, old Registration) error {
	rec, _, err := loadOpenRecord(env, old.Name)
	if err != nil {
		return err
	}
	rec.Folder, rec.Project = old.Folder, &old
	return saveOpenRecord(env, old.Name, rec)
}

// hasEntry says whether path is there; a failure to look counts as there, so that nothing is made over it.
func hasEntry(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// openAdding lets one add of a name run at a time; the returned function ends it and may be called twice.
func openAdding(env Env, name string) (func(), error) {
	if err := os.MkdirAll(openRecordDir(env), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(openRecordDir(env), name+".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("%s is being added by another command right now; nothing was changed", name)
	}
	return func() { f.Close() }, nil
}
