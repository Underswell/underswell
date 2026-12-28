package installcli

// A folder without Git gets one, with one first commit. The new .git folder is the only thing that Underswell makes in
// the user's folder: it is built in a folder of its own and put in place only with its first commit, and a .git that is
// there is never removed. A part with its own .git folder stays as it is: its files go into the folder's commit as
// ordinary files, listed by the part's own Git, so that the part's ignore rules hold too.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"underswell/internal/openimage"
)

const nul = "\x00"

// openGit makes the folder's repository when there is none, and puts it into the project's image.
func openGit(ctx context.Context, std IO, env Env, name string, rec *openRecord) error {
	folder, dot := rec.Folder, filepath.Join(rec.Folder, ".git")
	in := func(dir string, args ...string) Cmd {
		return git(append(append([]string{"-C", dir}, gitPrefix...), args...)...)
	}
	if rec.MadeGit && hasEntry(dot) { // an earlier run put it there, or the user did since
		res, err := env.Runner.Run(ctx, in(folder, "rev-parse", "-q", "--verify", "HEAD"))
		if err != nil {
			return err
		}
		if res.Exit != 0 {
			return fmt.Errorf("%s is there and git finds no commit in it (%s); it is left as it is: make a commit in it, or, if nothing in it is needed, delete it yourself", dot, lastLine(res.Stderr))
		}
	}
	d, _ := openDocker(env)
	if !hasEntry(dot) {
		res, err := env.Runner.Run(ctx, in(folder, "rev-parse", "--is-inside-work-tree"))
		if err != nil {
			return fmt.Errorf("git could not be run: %w", err)
		}
		if res.Exit == 0 {
			return nil // inside another repository: readFolder names its top folder
		}
		image, err := d.Latest(ctx, name)
		if err != nil {
			return err
		}
		commands, err := d.Commands(ctx, image.ID)
		if err != nil {
			return err
		}
		rec.MadeGit = true
		if err := saveOpenRecord(env, name, *rec); err != nil {
			return err
		}
		left, err := firstCommit(ctx, env.Runner, in, folder, commands.Output)
		if err != nil {
			return fmt.Errorf("%w; the folder is as it was", err)
		}
		line := "git: " + folder + " had no repository; made one with one first commit (undo: delete " + dot + ")"
		if len(left) > 0 {
			line += "; left out as secrets, installed packages or build output: " + strings.Join(left[:min(len(left), namedAtMost)], ", ")
			if n := len(left) - namedAtMost; n > 0 {
				line += fmt.Sprintf(" and %d more", n)
			}
		}
		fmt.Fprintln(std.Stdout, line)
	}
	if !rec.MadeGit {
		return nil
	}
	return openImageGit(ctx, std, env, name, dot)
}

// openImageGit copies the new repository into a new image of the project: the image was made before there was one.
func openImageGit(ctx context.Context, std IO, env Env, name, dot string) error {
	d, _ := openDocker(env)
	image, err := d.Latest(ctx, name)
	if err != nil {
		return err
	}
	container := openBox(d, "git", name)
	if err := d.Clear(ctx, container); err != nil {
		return err
	}
	if err := d.Start(ctx, image.ID, container, openimage.Limits{Offline: true}, nil, nil); err != nil {
		return err
	}
	defer d.Kill(context.WithoutCancel(ctx), container)
	if _, err := must(ctx, env.Runner, "copy the repository into the image", docker("cp", dot+"/.", container+":"+openimage.ProjectDir+"/.git")); err != nil {
		return err
	}
	late, err := d.Adopt(ctx, container)
	if err != nil {
		return fmt.Errorf("tell the image what was brought from the folder: %w", err)
	}
	if late {
		fmt.Fprintln(std.Stdout, "git: what the agent changed before the repository was made is in the project's image only, not in Git")
	}
	next, err := d.FreezeSame(ctx, container, name, image)
	if err != nil || !image.Passed {
		return err
	}
	if err := d.MarkPassed(ctx, name, next); err != nil || !d.Proved(ctx, image) {
		return err
	}
	// What the job changed before there was a repository is its first commit of its own.
	d.Folder = filepath.Dir(dot)
	_, lines := d.SaveGit(ctx, name, next, d.Folder, "")
	for _, line := range lines {
		fmt.Fprintln(std.Stdout, line)
	}
	return nil
}

// newGit begins the name of the folder of this run's own that the repository is built in, inside the user's folder,
// so that putting it in place is one rename.
const newGit = ".git-underswell-new"

// firstCommit makes folder a repository with one commit and returns what it left out beyond .gitignore.
func firstCommit(ctx context.Context, r Runner, in func(string, ...string) Cmd, folder string, output []string) (left []string, err error) {
	run := func(what string, c Cmd) (string, error) {
		res, err := must(ctx, r, what, c)
		return res.Stdout, err
	}
	// A name that nothing has: what is there, also what a killed run left, is not removed.
	building, err := os.MkdirTemp(folder, newGit+"-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if gone := os.RemoveAll(building); gone != nil && err != nil {
			err = fmt.Errorf("%w; %s could not be removed: %v", err, building, gone)
		}
	}()
	if _, err := run("make the repository", in(folder, "init", "--quiet", "--initial-branch=main", building)); err != nil {
		return nil, err
	}
	made := filepath.Join(building, ".git")
	// own is a command on the new repository, whose files are the folder's.
	own := func(args ...string) Cmd {
		return in(folder, append([]string{"--git-dir=" + made, "--work-tree=" + folder}, args...)...)
	}
	var files, nested []string
	var list func(dir string, args ...string) error
	list = func(dir string, args ...string) error {
		ls := append([]string{"ls-files", "-z", "--exclude-standard"}, args...)
		c := in(filepath.Join(folder, dir), ls...)
		if dir == "" {
			c = own(append(ls, "--exclude=/"+filepath.Base(building)+"/")...)
		}
		out, err := run("list the files of "+filepath.Join(folder, dir), c)
		if err != nil {
			return err
		}
		for _, entry := range strings.Split(out, nul) {
			file := path.Join(dir, entry)
			switch {
			case entry == "":
			case strings.HasSuffix(entry, "/"): // a part with its own repository
				if err := list(file, "--cached", "--others"); err != nil {
					return err
				}
			case dir == "":
				files = append(files, file)
			default:
				nested = append(nested, file)
			}
		}
		return nil
	}
	if err := list("", "--others"); err != nil {
		return nil, err
	}
	if len(nested) > 0 { // the folder's own ignore rules hold in the parts too
		c := own("check-ignore", "--no-index", "-z", "--stdin")
		c.Stdin = strings.Join(nested, nul) + nul
		res, err := r.Run(ctx, c)
		if err != nil {
			return nil, err
		}
		if res.Exit > 1 {
			return nil, fmt.Errorf("read the ignore rules: %s", lastLine(res.Stderr))
		}
		ignored := strings.Split(res.Stdout, nul)
		files = append(files, slices.DeleteFunc(nested, func(f string) bool { return slices.Contains(ignored, f) })...)
	}
	var built []string
	if !hasEntry(filepath.Join(folder, ".gitignore")) {
		built = append(slices.Clone(openimage.UsualOutput), slices.Collect(maps.Keys(openimage.OutputNames(output)))...)
	}
	var keep []string
	for _, file := range files {
		info, err := os.Lstat(filepath.Join(folder, file))
		switch {
		case errors.Is(err, os.ErrNotExist): // deleted in a part, not yet committed there
		case err != nil:
			return nil, err
		case openimage.Installed(file) || openimage.SecretFile(filepath.Join(folder, file)):
			left = append(left, openimage.ShortLeft(file))
		case openimage.OutputFile(file, built) != "":
			left = append(left, openimage.OutputFile(file, built))
		case info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0: // a link is committed as Git stores it
			keep = append(keep, file)
		}
	}
	slices.Sort(keep)
	left = slices.Compact(left)
	add := own("-c", "core.autocrlf=false", "update-index", "--add", "-z", "--stdin")
	add.Stdin = strings.Join(slices.Compact(keep), nul) + nul
	if _, err := run("add the files", add); err != nil {
		return nil, err
	}
	set := func(key, otherwise string) string {
		res, err := r.Run(ctx, own("config", key))
		if v := strings.TrimSpace(res.Stdout); err == nil && v != "" {
			otherwise = v
		}
		return key + "=" + otherwise
	}
	if _, err = run("make the first commit", own("-c", set("user.name", "Project"), "-c", set("user.email", "project@project.invalid"),
		"-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "--allow-empty", "--message=First commit: the folder as it was")); err != nil {
		return nil, err
	}
	// A rename takes the place of nothing that holds anything: a .git made meanwhile stays.
	if err := os.Rename(made, filepath.Join(folder, ".git")); err != nil {
		return nil, fmt.Errorf("put the new repository in place: %w", err)
	}
	return left, nil
}
