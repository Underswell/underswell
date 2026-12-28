package installcli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// bundle is B2: the project volume's repository, read-only in the recipe's hardened container, as one
// bundle of every ref piped into the upgrades volume; the bundle's heads must be the volume's refs.
// An installation without a project has no volume and no bundle.
func (u *upgradeRun) bundle(name string) error {
	project, registered, err := LoadRegistration(u.env.StateDir)
	if err != nil || !registered {
		return err
	}
	res, err := must(u.ctx, u.env.Runner, "read the volume's refs", u.volumeGit(project, "for-each-ref", "--format=%(objectname) %(refname)"))
	if err != nil {
		return err
	}
	refs := sortedLines(res.Stdout, "")
	if err := u.write(u.volumeGit(project, "bundle", "create", "-", "--all"), name); err != nil {
		return err
	}
	res, err = must(u.ctx, u.env.Runner, "list the bundle's heads", docker("run", "--rm", "--network=none",
		"--volume="+upgradesVolume+":/u:ro", "--entrypoint=git", u.env.Images.App, "bundle", "list-heads", "/u/"+name))
	if err != nil {
		return err
	}
	sum := u.volumeSum(name)
	if heads := sortedLines(res.Stdout, " refs/"); heads != refs || refs == "" || sum == "" {
		return errors.New("the bundle " + name + " does not hold the volume's refs: it is kept, nothing was migrated")
	}
	if err := u.keepShallow(project, name+".shallow"); err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(refs))
	u.say("backup: %s, %d refs, %s", name, strings.Count(refs, newline), sum)
	for _, f := range [][2]string{{"bundle", name}, {"bundle-sha256", sum}, {"bundle-project", project.Name}, {"heads-sha256", hex.EncodeToString(digest[:])}} {
		if err := u.fact(f[0], f[1]); err != nil {
			return err
		}
	}
	return nil
}

// keepShallow keeps the volume's shallow file beside the bundle: the bundle of a cut volume cannot be
// fetched into an empty repository without it. A full history has none and nothing is written.
func (u *upgradeRun) keepShallow(project Registration, name string) error {
	r := recipe{project: project, image: u.env.Images.App}
	list, err := readShallow(u.ctx, u.env.Runner, r)
	if err != nil || len(list) == 0 {
		return err
	}
	if err := u.write(r.tool(false, true, "cat", shallowPath), name); err != nil {
		return err
	}
	sum := u.volumeSum(name)
	if text := strings.Join(list, newline) + newline; sum != fmt.Sprintf("%x", sha256.Sum256([]byte(text))) {
		return errors.New("the copy " + name + " is not the volume's shallow file: it is kept, nothing was migrated")
	}
	u.say("backup: %s, %d commits where the history is cut, %s", name, len(list), sum)
	if err := u.fact("shallow", name); err != nil {
		return err
	}
	return u.fact("shallow-sha256", sum)
}

// upgradeRole labels the containers an upgrade reads the project volume in.
const upgradeRole = "project-upgrade"

// volumeGit is a Git command on the project volume's repository in the recipe's hardened container,
// the volume read-only.
func (u *upgradeRun) volumeGit(project Registration, rest ...string) Cmd {
	r := recipe{project: project, image: u.env.Images.App}
	args := append(append([]string{volumeUser}, gitEnv...), r.mount(true), "--entrypoint=git", r.image)
	return r.run(false, upgradeRole, append(append(append(args, gitPrefix...), "--git-dir="+repoPath), rest...)...)
}

// heads is the SHA-256 of the volume's refs, sorted, as the backup recorded them.
func (u *upgradeRun) heads(project Registration) (string, error) {
	res, err := must(u.ctx, u.env.Runner, "read the volume's refs", u.volumeGit(project, "for-each-ref", "--format=%(objectname) %(refname)"))
	digest := sha256.Sum256([]byte(sortedLines(res.Stdout, "")))
	return hex.EncodeToString(digest[:]), err
}

// sortedLines are the lines of text that hold part, sorted, each ending in a newline.
func sortedLines(text, part string) string {
	var lines []string
	for _, l := range strings.Split(text, newline) {
		if l = strings.TrimSpace(l); l != "" && strings.Contains(l, part) {
			lines = append(lines, l+newline)
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}
