package installcli

import (
	_ "embed"
	"strings"
)

// initScript prepares the volumes inside a one-shot application container: the database superuser's
// password is made there, in the secrets volume, and copied for the database's uid into the volume
// only the database mounts; uw-setup makes the role secrets. Nothing of it reaches the host's disk,
// the command's arguments or its output.
//
//go:embed init.sh
var initScript string

// initCmd runs initScript with every volume of the installation mounted and no network.
func initCmd(m Images) Cmd {
	return docker("run", "--rm", "--network=none",
		"--volume=uw-secrets:"+secretsDir, "--volume=uw-pgsecret:/pgsecret", "--volume=uw-backups:"+backupsDir,
		"--volume=uw-claude-session:/session-claude", "--volume=uw-codex-session:/session-codex",
		"--volume=uw-claude-session-2:/session-claude-2", "--volume=uw-codex-session-2:/session-codex-2",
		"--volume=uw-opencode-session:/session-opencode", "--volume=uw-opencode-session-2:/session-opencode-2",
		"--volume=uw-copilot-session:/session-copilot", "--volume=uw-copilot-session-2:/session-copilot-2",
		"--volume="+recordVolume+":"+machinesDir,
		"--volume="+sourceVolume+":"+sourcesDir, "--entrypoint=sh", m.App, "-c", strings.TrimSpace(initScript))
}

// setupCmd runs one uw-setup subcommand in the shared network namespace, where the database is
// the loopback address uw-setup is pinned to.
func setupCmd(m Images, sub string) Cmd {
	return docker("run", "--rm", "--network=container:"+netContainer, "--volume=uw-secrets:"+secretsDir,
		m.App, "uw-setup", sub, "--profile", "container")
}

// markerCmd asks whether the installed marker exists: exit 0 yes, exit 1 no.
func markerCmd(m Images) Cmd {
	return docker("run", "--rm", "--network=none", "--volume=uw-secrets:"+secretsDir+":ro",
		"--entrypoint=sh", m.App, "-c", "[ -f "+marker+" ]")
}

// markCmd writes the installed marker.
func markCmd(m Images) Cmd {
	return docker("run", "--rm", "--network=none", "--volume=uw-secrets:"+secretsDir,
		"--entrypoint=touch", m.App, marker)
}

// readyCmd asks the database whether it accepts connections.
func readyCmd() Cmd {
	return docker("exec", dbContainer, "pg_isready", "-p", "5434", "-U", "underswell", "-d", "underswell")
}

// composeCmd is docker compose with the rendered composition on stdin: no file on the host.
func composeCmd(text string, args ...string) Cmd {
	c := docker(append([]string{"compose", "-f", "-"}, args...)...)
	c.Stdin = text
	c.Env = []string{"COMPOSE_PROJECT_NAME=uwinstall", "COMPOSE_DISABLE_ENV_FILE=1", // a .env of the folder it runs in would name another
		"COMPOSE_REMOVE_ORPHANS=0"} // a composition without the page must not remove it: its key is read from it
	return c
}
