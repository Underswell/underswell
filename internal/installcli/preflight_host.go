package installcli

import (
	"context"
	"slices"
	"strings"
)

// diskFloor is the free space the images, the database and one project need: 10 GiB.
const diskFloor = 10 << 30

// checkPort: the console's address is free, or this installation's own forwarder publishes exactly it.
func checkPort(ctx context.Context, env Env) Finding {
	const name = "port"
	consoleAddr := env.Images.consoleAddr()
	if env.PortFree(consoleAddr) {
		return passed(name, consoleAddr+" is free")
	}
	res, err := env.Runner.Run(ctx, docker("port", netContainer, "7422/tcp"))
	if err == nil && res.Exit == 0 && slices.Contains(strings.Fields(res.Stdout), consoleAddr) {
		return passed(name, consoleAddr+" is held by this installation")
	}
	return stop(name, consoleAddr+" is in use by another program",
		"stop the program that listens on "+consoleAddr+" (ss -ltnp names it), or choose another port: underswell down, remove the containers (docs/install.md), underswell port PORT, underswell up")
}

// checkDisk: the file system of the daemon's data has the floor free.
func checkDisk(ctx context.Context, env Env) Finding {
	const name = "disk"
	res, err := env.Runner.Run(ctx, docker("info", "--format", "{{.DockerRootDir}}"))
	root := strings.TrimSpace(res.Stdout)
	if err != nil || res.Exit != 0 || root == "" {
		return stop(name, "the daemon's data directory cannot be read", "run docker info and repair what it reports")
	}
	free, err := env.DiskFree(root)
	if err != nil {
		return stop(name, "the free space of "+root+" cannot be read", "check that "+root+" exists and can be read")
	}
	if free < diskFloor {
		return stop(name, "less than 10 GiB free under "+root, "free disk space on the file system of "+root)
	}
	if w, ok := diskWarning(root, free); ok {
		return w
	}
	return passed(name, "20 GiB or more free under "+root)
}

// checkLinger: without linger the account's daemon does not start at boot. A warning.
func checkLinger(ctx context.Context, env Env) Finding {
	const name = "linger"
	res, err := env.Runner.Run(ctx, Cmd{Name: "loginctl", Args: []string{"show-user", env.User, "--property=Linger"}})
	if err == nil && res.Exit == 0 && strings.TrimSpace(res.Stdout) == "Linger=yes" {
		return passed(name, "linger is on for "+env.User)
	}
	return Finding{Check: name, Detail: "linger is off for " + env.User + ": nothing starts after a reboot until a login",
		Next: "loginctl enable-linger " + env.User}
}
