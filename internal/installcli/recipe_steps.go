package installcli

import "strings"

// The commands, as argv lists.

// commit reads the branch's commit in the folder (block 1).
func (p recipe) commit() Cmd {
	return git(append(append([]string{"-C", p.project.Folder}, gitPrefix...),
		"rev-parse", "--verify", "--end-of-options", p.project.Ref+"^{commit}")...)
}

// Block 2: the inspect that must answer "no such volume", the create and the label read-back.
func (p recipe) inspect() Cmd { return docker("volume", "inspect", p.project.Volume()) }

func (p recipe) create() Cmd {
	return docker("volume", "create", "--label", "uw.project="+p.project.Name, p.project.Volume())
}

func (p recipe) labels() Cmd {
	return docker("volume", "inspect", "--format", "{{json .Labels}}", p.project.Volume())
}

// Block 3: the prepare container, the only one with a shell and with CHOWN.
func (p recipe) prepare() Cmd {
	return p.run(false, prepareRole, "--user=0:0", "--cap-add=CHOWN", p.mount(false), "--entrypoint=sh", p.image,
		"-c", strings.TrimSpace(prepareScript))
}

// Block 4: the absence check, the init with no template, and the config's type and bytes.
func (p recipe) statRepo() Cmd {
	return p.run(false, seedRole, volumeUser, p.mount(true), "--entrypoint=stat", p.image, "-c", "%F", repoPath)
}

func (p recipe) init() Cmd { return p.gitRun(false, "init", "--quiet", "--bare", "--template=") }

func (p recipe) statConfig() Cmd {
	return p.run(false, seedRole, volumeUser, p.mount(true), "--entrypoint=stat", p.image, "-c", "%F", repoPath+"/config")
}

func (p recipe) catConfig() Cmd {
	return p.run(false, seedRole, volumeUser, p.mount(true), "--entrypoint=cat", p.image, repoPath+"/config")
}

// Block 5: the pack leaves the folder on stdout and enters the volume only through index-pack.
func (p recipe) pack() Cmd {
	c := git(append(append([]string{"-C", p.project.Folder}, gitPrefix...),
		"pack-objects", "--stdout", "--revs", "--threads=1")...)
	c.Stdin = p.project.BaseCommit + newline
	return c
}

func (p recipe) indexPack() Cmd {
	return p.gitRun(true, "-c", "pack.writeReverseIndex=false", "index-pack", "--stdin", "--strict", "--threads=1")
}

// Block 6: the branch is created with an empty old value, so an existing one is refused.
func (p recipe) updateRef() Cmd {
	return p.gitRun(false, "update-ref", "--no-deref", p.project.Ref, p.project.BaseCommit, "")
}
