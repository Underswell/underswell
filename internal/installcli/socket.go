package installcli

import (
	"strconv"
	"strings"
)

// rootlessSocket is where the rootless daemon of the account uid listens.
func rootlessSocket(uid int) string { return "/run/user/" + strconv.Itoa(uid) + "/docker.sock" }

const noContext = "DOCKER_CONTEXT="

// daemonSocket decides the one daemon of the command from DOCKER_HOST as the account set it:
// the socket the application mounts, and what the real runner adds to the environment of the
// programs it starts. With DOCKER_HOST unset the docker client would follow its current
// context, which may name another daemon than the one mounted (lane A proof, observation O3):
// the command then sets DOCKER_HOST itself, to the account's rootless socket. A DOCKER_HOST
// that is not a unix socket gives no socket; the preflight stops there. DOCKER_CONTEXT goes before DOCKER_HOST in the
// docker client, so it is emptied for every program of every command.
func daemonSocket(dockerHost string, uid int) (socket string, extra []string) {
	if dockerHost == "" {
		socket = rootlessSocket(uid)
		return socket, []string{"DOCKER_HOST=unix://" + socket, noContext}
	}
	socket, _ = strings.CutPrefix(dockerHost, "unix://")
	if socket == dockerHost {
		return "", []string{noContext}
	}
	return socket, []string{noContext}
}

// hostRemedy is the end of a next action when the daemon asked is not the account's rootless
// one because DOCKER_HOST names another: the value seen is never the remedy (observation O2).
func hostRemedy(dockerHost, rootless string) string {
	if dockerHost == "" || dockerHost == "unix://"+rootless {
		return ""
	}
	return "; unset DOCKER_HOST or set it to unix://" + rootless
}
