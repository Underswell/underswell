package openimage

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"underswell/internal/sandbox"
)

// Where a task's containers find the binaries of the present release, not the ones of the day the image was made.
const BinDir = sandbox.OpenBinDir

// Bin is the volume with the binaries of the image core, filled once; it is mounted read-only at BinDir.
func (d Docker) Bin(ctx context.Context, core string) (string, error) {
	id, err := d.run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", core)
	if err != nil {
		return "", err
	}
	id = strings.TrimPrefix(strings.TrimSpace(id), "sha256:")
	volume := d.name("bin-" + id[:min(12, len(id))])
	_, err = d.run(ctx, nil, "run", "--rm", "--network=none", "--user=0:0", "--volume="+volume+":/to", "--entrypoint=sh", core,
		"-c", "test -e /to/.done || { cp -a /usr/local/bin/. /to/ && touch /to/.done; }")
	return volume, err
}

// TaskArgs are the flags of a task's container of the project's image, in place of the closed hardening: root in
// the group of the socket, writable, the project's variables, and the network with the outside servers cut, which
// after does once the container runs. The caller mounts Bin at BinDir and gives the tool server's arguments.
func (d Docker) TaskArgs(ctx context.Context, image string, l Limits) (args []string, after func(ctx context.Context, container string) error, err error) {
	c, err := d.Commands(ctx, image)
	if err != nil {
		return nil, nil, err
	}
	out, err := d.run(ctx, nil, InspectArgs([]string{image})...)
	if err != nil {
		return nil, nil, err
	}
	cut := c.Outside
	found, err := d.machine(&c, out)
	if err != nil {
		return nil, nil, err
	}
	if found.Real {
		cut = nil
	}
	if l.Memory == "" {
		l.Memory = "8g"
	}
	// The user and the entrypoint are the sandbox's own: the agent's container and the verifier differ in them.
	args = []string{"--init", "--memory=" + l.Memory, "--pids-limit=16384",
		"--workdir=" + ProjectDir, "--env=HOME=/root"}
	if l.CPUs != "" {
		args = append(args, "--cpus="+l.CPUs)
	}
	for k, v := range c.Env {
		args = append(args, "--env="+k+"="+v)
	}
	args = append(args, NetArgs(cut, l.Offline)...)
	if !l.Offline {
		network, err := d.projectNetwork(ctx, found.Project)
		if err != nil {
			return nil, nil, err
		}
		args = append(args, network)
	}
	if found.On != "" {
		args = append(args, "--volume="+d.onVolume(found.Project)+":"+onDir+":ro")
	}
	return args, func(ctx context.Context, container string) error {
		if l.Offline {
			return nil
		}
		return d.Isolate(ctx, container, cut)
	}, nil
}

// here says where the project is when the commands run in this container.
type here struct {
	project, state string
	started        []int // the process groups of what was started and left to run
}

// Here is a client that runs what Docker would run by docker exec in this container instead: the judge's.
func Here(project, state string, say func(string)) Docker {
	return Docker{Say: say, local: &here{project: project, state: state}}
}

func (d Docker) dir() string {
	if d.local != nil {
		return d.local.project
	}
	return ProjectDir
}

func (d Docker) state() string {
	if d.local != nil {
		return d.local.state
	}
	return "/uw"
}

// keep starts a process that is left to run and remembers it; each one is in a process group of its own.
func (h *here) keep(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	h.started = append(h.started, cmd.Process.Pid)
	go cmd.Wait()
	return nil
}

// end stops what was started after the first n, with all that they started in their groups.
func (h *here) end(n int) {
	started := h.started[n:]
	h.started = h.started[:n]
	alive := func() bool {
		return slices.ContainsFunc(started, func(pid int) bool { return syscall.Kill(-pid, 0) == nil })
	}
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		for _, pid := range started {
			syscall.Kill(-pid, signal)
		}
		for end := time.Now().Add(5 * time.Second); alive() && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
	}
}

// command is the process of the arguments of docker exec, and whether it is left to run.
func (h *here) command(ctx context.Context, args []string) (cmd *exec.Cmd, detach bool, err error) {
	name, dir, env := "", h.project, os.Environ()
	var account *syscall.Credential
	rest := args[1:]
	for ; len(rest) > 0 && strings.HasPrefix(rest[0], "--"); rest = rest[1:] {
		flag, value, _ := strings.Cut(rest[0], "=")
		switch flag {
		case "--detach":
			detach = true
		case "--user":
			name = value
		case "--workdir":
			dir = value
		}
	}
	// Only root can run as another user; without one of that name everything stays as it is.
	if u, err := user.Lookup(name); err == nil && name != "root" && os.Getuid() == 0 {
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		account = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
		ids, _ := u.GroupIds()
		for _, id := range ids {
			if g, err := strconv.Atoi(id); err == nil {
				account.Groups = append(account.Groups, uint32(g))
			}
		}
		env = append(env, "HOME="+u.HomeDir, "USER="+u.Username, "LOGNAME="+u.Username)
	}
	if detach {
		ctx = context.WithoutCancel(ctx)
	}
	cmd = exec.CommandContext(ctx, rest[1], rest[2:]...) // rest[0] is the container
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: account, Setsid: true}
	cmd.WaitDelay = 5 * time.Second
	return cmd, detach, nil
}

// The judge's steps: the logs made ready and the services started; the application's commands; a command to its
// end; a command of tests with what its report says.

// Services starts the services. One whose sign of life is there already, left by an earlier run, is not started
// again.
func (d Docker) Services(ctx context.Context, c Commands, wait time.Duration) (out []Outcome) {
	if wait == 0 {
		wait = 10 * time.Minute
	}
	d.prepare(ctx, "here", c.User)
	for i, s := range c.Services {
		name := "service-" + strconv.Itoa(i+1)
		if ready := s.sign(); ready != "" && d.probe(ctx, "here", c.User, ready, probeLimit) == nil {
			out = append(out, Outcome{Name: name, Cmd: s.Cmd})
			continue
		}
		out = append(out, d.start(ctx, "here", c.User, name, s, wait))
	}
	return out
}

// App starts the application's commands as the check does; stop ends them, so that the next run starts anew.
func (d Docker) App(ctx context.Context, c Commands, wait time.Duration) (out []Outcome, stop func()) {
	if wait == 0 {
		wait = 10 * time.Minute
	}
	n := len(d.local.started)
	return d.app(ctx, "here", c, Limits{Ready: wait}), func() { d.local.end(n) }
}

// Command runs one command of the project to its end.
func (d Docker) Command(ctx context.Context, c Commands, name, cmd string) Outcome {
	return d.command(ctx, "here", c.User, name, cmd, 0)
}

// Test runs one command of the project's tests and gives the cases that its reports name.
func (d Docker) Test(ctx context.Context, c Commands, name, cmd string) (TestRun, []Case) {
	return d.test(ctx, "here", c, name, cmd, 0)
}

// ForgetReports removes the test reports of the file's report place, except those that keep names.
func (d Docker) ForgetReports(ctx context.Context, c Commands, keep func(name string) bool) error {
	return d.forgetReports(ctx, "here", c.Report, keep)
}
