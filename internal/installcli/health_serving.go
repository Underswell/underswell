package installcli

import (
	"strings"

	"underswell/internal/startcheck"
)

// reading is the output of a docker command that reads a container, trimmed; a runner error or any non-zero exit is an
// error that carries the daemon's last line, so that a failed reading is never taken for an empty one.
func (u *upgradeRun) reading(what string, c Cmd) (string, error) {
	res, err := must(u.ctx, u.env.Runner, what, c)
	return strings.TrimSpace(res.Stdout), err
}

// restarts is the application's restart count and id, or empty when they cannot be read.
func (u *upgradeRun) restarts() string {
	got, err := u.reading("read the restarts", docker("inspect", "--format", "{{.RestartCount}} {{.Id}}", appContainer))
	if err != nil {
		return ""
	}
	return got
}

// serving is H1 to H4 and H6 of a registered project: each check that fails, by name.
func (u *upgradeRun) serving(project Registration) []string {
	var miss []string
	read := func(c Cmd) string { res, _ := u.env.Runner.Run(u.ctx, c); return strings.TrimSpace(res.Stdout) }
	_, digest, _ := strings.Cut(u.env.Images.App, "@")
	if got, err := u.reading("inspect the application", docker("inspect", "--format", "{{.State.Running}} {{.Image}} {{.RestartCount}}", appContainer)); err != nil {
		miss = append(miss, "H1 "+err.Error())
	} else if got != "true "+digest+" 0" && (!u.served || !strings.HasPrefix(got, "true "+digest+" ")) {
		// An application that was in use may have restarted: the machine did.
		miss = append(miss, "H1 the application is "+got)
	}
	text, _ := Compose(u.env.Images, u.env.Socket, &project)
	if got, err := u.reading("inspect the application's argv", docker("inspect", "--format", "{{range .Config.Cmd}}{{println .}}{{end}}", appContainer)); err != nil {
		miss = append(miss, "H2 "+err.Error())
	} else if got != strings.Join(serviceCommand(text, "app"), newline) {
		miss = append(miss, "H2 the application's argv is not the rendered one")
	}
	for _, p := range [][2]string{{"/console/sign-in", "200"}, {"/auth/session", "401"}, {"/api/tasks", "401"}, {"/api/model-assignment", "401"}} {
		if got := read(Cmd{Name: "curl", Args: []string{"-s", "-o", "/dev/null", "-w", "%{http_code}", "http://" + u.env.Images.consoleAddr() + p[0]}}); got != p[1] {
			miss = append(miss, "H3 "+p[0]+" answers "+got)
		}
	}
	res, err := must(u.ctx, u.env.Runner, "read the application's log", docker("logs", "--since", u.known("started"), appContainer))
	if err != nil {
		miss = append(miss, "H4 "+err.Error())
	}
	for _, line := range strings.Split(res.Stdout+res.Stderr, newline) {
		if strings.Contains(line, startcheck.AssignmentRefusal) || strings.Contains(line, "engine: the ") && strings.Contains(line, "runtime's") {
			miss = append(miss, "H4 "+strings.TrimSpace(line))
		}
	}
	if heads, err := u.heads(project); err != nil {
		miss = append(miss, "H6 "+err.Error())
	} else if heads != u.known("heads-sha256") && !u.served {
		miss = append(miss, "H6 the project volume's refs are not the bundle's")
	}
	// Whatever the work landed since, the registered branch is there.
	verify := u.volumeGit(project, "rev-parse", "--verify", "--quiet", project.Ref+"^{commit}")
	if res, err := u.env.Runner.Run(u.ctx, verify); err != nil || res.Exit != 0 && res.Exit != 1 {
		miss = append(miss, "H6 the branch cannot be read: "+lastLine(res.Stderr))
	} else if res.Exit == 1 {
		miss = append(miss, "H6 the branch "+strings.TrimPrefix(project.Ref, "refs/heads/")+" is not in the project volume")
	}
	if got, err := u.reading("inspect the delivery watch", docker("inspect", "--format", "{{.State.Running}}", deliverContainer)); err != nil {
		miss = append(miss, "H6 "+err.Error())
	} else if got != "true" {
		miss = append(miss, "H6 the delivery watch is not running")
	}
	if u.served {
		if now := u.restarts(); now == "" || now != u.before {
			miss = append(miss, "H1 the application restarts: "+u.before+", then "+now)
		}
	}
	return miss
}

// serviceCommand is the command list of a service of a rendered composition, one argument a line.
func serviceCommand(text, service string) []string {
	var args []string
	in, list := false, false
	for _, line := range strings.Split(text, newline) {
		switch {
		case strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   "):
			in, list = line == "  "+service+":", false
		case in && line == "    command:":
			list = true
		case in && list && strings.HasPrefix(line, "      - "):
			args = append(args, strings.TrimPrefix(line, "      - "))
		default:
			list = false
		}
	}
	return args
}
