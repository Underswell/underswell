package installcli

// The commands of underswell project sync, the folder to volume direction. The objects enter the
// volume only as the recipe's blocks 5 and 6 do it.

import (
	"context"
	"strings"
)

// syncRole labels the container that reads the volume's commit.
const syncRole = "project-sync"

// tipCmd reads the landed commit of the registered branch in the volume: uw-deliver --tip in
// the application image, which applies the raw validation of every reader of the volume
// first. The volume is read-only, the uid is the volume's, and no folder is mounted.
func tipCmd(m Images, p Registration) Cmd {
	r := recipe{project: p, image: m.App}
	return r.run(false, syncRole, volumeUser, r.mount(true), "--entrypoint=uw-deliver", m.App, "--tip", "--ref="+p.Ref)
}

// ancestorCmd asks the folder whether commit a is b or an ancestor of b: exit 0 yes, 1 no.
func (p recipe) ancestorCmd(a, b string) Cmd {
	return git(append(append([]string{"-C", p.project.Folder}, gitPrefix...), "merge-base", "--is-ancestor", a, b)...)
}

// attemptLabel is the label every container of an attempt carries (LabelAttempt of
// internal/sandbox, labelAttempt of internal/engine). No label of theirs names the project.
const attemptLabel = "uw.attempt"

// attemptsCmd lists the attempt containers of the installation's daemon, in any state, by the label
// alone, as the engine's own read of what an attempt left does.
func attemptsCmd() Cmd {
	return docker("ps", "--all", "--format", "{{.Names}}", "--filter=label="+attemptLabel)
}

// jobsRunning are the running jobs of the open mode, found by their own label: they are no attempts, and what changes
// the installation under one waits for it too. The daemon is asked also without a local record: the console has none.
func jobsRunning(ctx context.Context, env Env) ([]string, error) {
	res, err := must(ctx, env.Runner, "read the running jobs", docker("ps", "--format", "{{.Names}}", "--filter=label=uw.role=open-job"))
	return strings.Fields(res.Stdout), err
}

// packNew is block 5's pack for the commits of mine that the volume, at theirs, lacks.
func (p recipe) packNew(theirs, mine string) Cmd {
	c := p.pack()
	c.Stdin = mine + newline + "^" + theirs + newline
	return c
}

// checkCut is checkPack with the shallow list that the volume would have: a file of the check's own container.
func (p recipe) checkCut(list []string) Cmd {
	return p.check([]string{"--env=GIT_SHALLOW_FILE=/tmp/shallow", "--env=UW_CUT=" + strings.Join(list, " ")},
		"sh", "-c", `printf '%s\n' $UW_CUT >"$GIT_SHALLOW_FILE" && exec git "$@"`, "git")
}

// checkPack reads a pack with the volume's own Git and writes nothing in the volume: index-pack
// --strict in the recipe's container, the volume read-only, its objects borrowed and the new ones
// written to a volume of the container's own, on disk, which goes with it. A pack that would fail in the volume fails here first, where
// it leaves no file behind.
func (p recipe) checkPack() Cmd {
	return p.check(nil, "git")
}

// check is the checking container: program is what starts Git in it, with the arguments before Git's.
func (p recipe) check(env []string, program string, before ...string) Cmd {
	args := append([]string{volumeUser}, gitEnv...)
	args = append(args, "--env=GIT_OBJECT_DIRECTORY=/var/tmp", "--env=GIT_ALTERNATE_OBJECT_DIRECTORIES="+repoPath+"/objects")
	args = append(append(args, env...), "--volume=/var/tmp", p.mount(true), "--entrypoint="+program, p.image)
	args = append(append(append(args, before...), gitPrefix...), "--git-dir="+repoPath, "-c", "pack.writeReverseIndex=false", "index-pack", "--stdin", "--strict", "--threads=1")
	return p.run(true, syncRole, args...)
}

// moveRef is block 6 for an existing branch: it goes to mine only if it is still at theirs.
func (p recipe) moveRef(theirs, mine string) Cmd {
	return p.gitRun(false, "update-ref", "--no-deref", p.project.Ref, mine, theirs)
}
