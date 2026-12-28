package sandbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// gitRunner runs one argv where the transfer happens: through docker exec in a one-shot
// container for the engine, or on the host.
type gitRunner func(argv ...string) (string, error)

// bareGit is noHooks on a given git directory.
func bareGit(gitDir string, args ...string) []string {
	return join(noHooks, []string{"--git-dir=" + gitDir}, args)
}

// transferCloneArgv is the addendum's bare clone: git's transport only, no submodules, and no
// template, so the repository holds exactly the raw validation's closed list and uw-land can apply
// sourcedriver.ValidateSource unchanged.
func transferCloneArgv(src, repo string) []string {
	return join(noHooks, []string{"clone", "--bare", "--template=", "--no-local", "--no-recurse-submodules", src, repo})
}

// successorCloneArgv is the addendum's clone of the successor's worktree, without a checkout.
func successorCloneArgv(repo, work string) []string {
	return join(noHooks, []string{"clone", "--no-local", "--no-checkout", "--no-recurse-submodules", repo, work})
}

// transferPinArgv creates the pinned ref; git refuses an object the repository does not hold.
func transferPinArgv(repo, commit string) []string {
	return bareGit(repo, "update-ref", PinnedRef, commit)
}

// transferRefsArgv lists every ref with the object it names.
func transferRefsArgv(gitDir string) []string {
	return bareGit(gitDir, "for-each-ref", "--format=%(objectname) %(refname)")
}

func transferDeleteRefArgv(repo, ref string) []string { return bareGit(repo, "update-ref", "-d", ref) }

// transferHeadArgv points the transfer repository's HEAD at the pinned ref, so the successor's
// clone has a HEAD that exists.
func transferHeadArgv(repo string) []string { return bareGit(repo, "symbolic-ref", "HEAD", PinnedRef) }

// transferFsckArgv proves every object the pinned commit reaches is in the repository itself.
func transferFsckArgv(repo string) []string {
	return bareGit(repo, "fsck", "--connectivity-only", "--no-dangling")
}

// canonicalConfigWriteArgv writes CanonicalConfig into a new file beside the repository's config
// and renames it over the config, so that a symlink at that path is replaced, never followed. It
// uses only the image's shell and coreutils: no new binary (106-11).
func canonicalConfigWriteArgv(repo string) []string {
	return []string{"sh", "-c", `printf '%s' "$1" > "$2/config.uw-canonical" && mv -f "$2/config.uw-canonical" "$2/config"`,
		"sh", CanonicalConfig, repo}
}

// configTypeArgv names the type of the repository's config without following a symlink.
func configTypeArgv(repo string) []string { return []string{"stat", "-c", "%F", repo + "/config"} }

// configReadArgv reads the repository's config back.
func configReadArgv(repo string) []string { return []string{"cat", repo + "/config"} }

// checkCanonicalConfig reads the repository's config back and refuses anything but a regular file
// whose bytes are exactly CanonicalConfig: a symlink, another type, an extra key, an include or a
// remote fails closed; nothing is normalized.
func checkCanonicalConfig(run gitRunner, repo string) error {
	kind, err := run(configTypeArgv(repo)...)
	if err != nil {
		return fmt.Errorf("canonical config: %w", err)
	}
	if got := strings.TrimSuffix(kind, "\n"); got != "regular file" && got != "regular empty file" {
		return fmt.Errorf("the repository's config is a %s, not a regular file", got)
	}
	got, err := run(configReadArgv(repo)...)
	if err != nil {
		return fmt.Errorf("canonical config: %w", err)
	}
	if got != CanonicalConfig {
		return fmt.Errorf("the repository's config is not the canonical three-key config: %q", got)
	}
	return nil
}

// objectsInfoArgv lists objects/info, where git would name a repository it borrows objects from.
func objectsInfoArgv(repo string) []string { return []string{"ls", "-A", repo + "/objects/info"} }

// transferResolveArgv names the commit the pinned ref points at.
func transferResolveArgv(repo string) []string {
	return bareGit(repo, "rev-parse", "--verify", PinnedRef+"^{commit}")
}

// copyObjects copies the accepted commit's objects from the worktree src into the bare
// repository repo, leaves the pinned ref at commit as its only ref, and proves the objects are
// its own through a connectivity check after refusing alternates.
func copyObjects(run gitRunner, src, repo, commit string) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("accepted commit %q is not a 40-character commit digest", commit)
	}
	steps := [][]string{transferCloneArgv(src, repo), canonicalConfigWriteArgv(repo), transferPinArgv(repo, commit)}
	for _, argv := range steps {
		if _, err := run(argv...); err != nil {
			return fmt.Errorf("transfer copy: %w", err)
		}
	}
	refs, err := run(transferRefsArgv(repo)...)
	if err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	for _, ref := range refNames(refs) {
		if ref == PinnedRef {
			continue
		}
		if _, err := run(transferDeleteRefArgv(repo, ref)...); err != nil {
			return fmt.Errorf("transfer copy: %w", err)
		}
	}
	if _, err := run(transferHeadArgv(repo)...); err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	info, err := run(objectsInfoArgv(repo)...)
	if err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	if slices.Contains(strings.Fields(info), "alternates") {
		return errors.New("the transfer repository borrows objects from another repository (objects/info/alternates)")
	}
	if _, err := run(transferFsckArgv(repo)...); err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	if err := checkCanonicalConfig(run, repo); err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	return checkPinned(run, repo, commit)
}

// checkPinned checks that the repository's only ref is the pinned one, at commit.
func checkPinned(run gitRunner, repo, commit string) error {
	refs, err := run(transferRefsArgv(repo)...)
	if err != nil {
		return fmt.Errorf("transfer check: %w", err)
	}
	if err := onlyPinned(refs, commit); err != nil {
		return err
	}
	resolved, err := run(transferResolveArgv(repo)...)
	if err != nil {
		return fmt.Errorf("transfer check: %w", err)
	}
	if got := strings.TrimSpace(resolved); got != commit {
		return fmt.Errorf("the transfer's pinned ref is at %s, not at the accepted commit %s", got, commit)
	}
	return nil
}

// populateFrom checks the transfer repository repo (only the pinned ref, at commit), clones it
// into the empty worktree work, checks that every ref of the clone names commit, and checks the
// worktree out at commit, detached. The caller then checks the worktree and its digest.
func populateFrom(run gitRunner, repo, work, commit string) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("accepted commit %q is not a 40-character commit digest", commit)
	}
	if err := checkPinned(run, repo, commit); err != nil {
		return err
	}
	if _, err := run(successorCloneArgv(repo, work)...); err != nil {
		return fmt.Errorf("transfer populate: %w", err)
	}
	refs, err := run(transferRefsArgv(work + "/.git")...)
	if err != nil {
		return fmt.Errorf("transfer populate: %w", err)
	}
	lines := refLines(refs)
	if len(lines) == 0 {
		return errors.New("the successor's clone holds no ref")
	}
	for _, l := range lines {
		if l[0] != commit {
			return fmt.Errorf("the successor's clone holds ref %s at %s, not at the accepted commit %s", l[1], l[0], commit)
		}
	}
	if _, err := run(snapshotCheckoutArgv(commit)...); err != nil {
		return fmt.Errorf("transfer populate: %w", err)
	}
	return nil
}

// onlyPinned checks a for-each-ref listing ("<object> <ref>" per line): exactly the pinned ref,
// at commit.
func onlyPinned(forEachRef, commit string) error {
	lines := refLines(forEachRef)
	if len(lines) != 1 || lines[0][1] != PinnedRef || lines[0][0] != commit {
		return fmt.Errorf("the transfer repository must hold only %s at %s; it holds %q", PinnedRef, commit, strings.TrimSpace(forEachRef))
	}
	return nil
}

// refLines splits a for-each-ref listing into its object and ref name pairs.
func refLines(forEachRef string) [][2]string {
	var out [][2]string
	for _, line := range strings.Split(strings.TrimSpace(forEachRef), "\n") {
		if obj, ref, ok := strings.Cut(line, " "); ok {
			out = append(out, [2]string{obj, ref})
		}
	}
	return out
}

func refNames(forEachRef string) []string {
	var names []string
	for _, l := range refLines(forEachRef) {
		names = append(names, l[1])
	}
	return names
}
