package installcli

// The commands: the read-back of a new project volume. Each mounts the volume read-only.

// gitRead is a Git command of the image on the volume's repository, with the fixed
// environment and prefix, the volume read-only.
func (p recipe) gitRead(rest ...string) Cmd {
	args := append([]string{volumeUser}, gitEnv...)
	args = append(args, p.mount(true), "--entrypoint=git", p.image)
	args = append(args, gitPrefix...)
	args = append(args, "--git-dir="+repoPath)
	return p.run(false, seedRole, append(args, rest...)...)
}

func (p recipe) isBare() Cmd { return p.gitRead("rev-parse", "--is-bare-repository") }

// symbolic exits 1 for a direct ref.
func (p recipe) symbolic() Cmd { return p.gitRead("symbolic-ref", "-q", p.project.Ref) }

func (p recipe) tip() Cmd { return p.gitRead("show-ref", "--verify", "--hash", p.project.Ref) }

// entries lists every entry of the repository.
func (p recipe) entries() Cmd {
	return p.run(false, seedRole, volumeUser, p.mount(true), "--entrypoint=find", p.image, repoPath, "-mindepth", "1")
}
