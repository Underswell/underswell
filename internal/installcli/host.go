package installcli

import (
	"net"
	"os"
	"os/user"
	"path/filepath"
	"syscall"
	"time"
)

// Host is the environment of the real machine: the programs on PATH, this build's images, the
// state directory under XDG_STATE_HOME (or .local/state of the home), the placed releases under
// XDG_DATA_HOME (or .local/share) as install.sh placed them, and one daemon for the
// docker client and the mount: DOCKER_HOST, or the account's rootless socket (daemonSocket).
func Host() Env {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	home, _ := os.UserHomeDir()
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		state = filepath.Join(home, ".local", "state")
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	self, _ := os.Executable()
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	set := os.Getenv("DOCKER_HOST")
	socket, extra := daemonSocket(set, os.Getuid())
	runner := ExecRunner{Env: extra}
	return Env{
		Runner:   runner,
		Images:   Release,
		StateDir: filepath.Join(state, "underswell"),
		User:     name,
		Socket:   socket, DockerHost: set, Rootless: rootlessSocket(os.Getuid()),

		DaemonConfig: filepath.Join(orEnv("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "docker", "daemon.json"),

		PortFree: portFree,
		DiskFree: diskFree,
		Sleep:    time.Sleep,
		Terminal: func() bool { return isTerminal(os.Stdin) },
		Attach:   runner.Attach,
		Line:     typedLines(os.Stdin),
		Locale:   orEnv("LC_ALL", orEnv("LC_MESSAGES", os.Getenv("LANG"))),
		DataDir:  orEnv("UNDERSWELL_DATA_DIR", filepath.Join(data, "underswell")),
		Link:     filepath.Join(orEnv("UNDERSWELL_BIN_DIR", filepath.Join(home, ".local", "bin")), "underswell"),
		Self:     self,
		Exec: func(path string, args []string) error {
			return syscall.Exec(path, append([]string{"underswell"}, args...), os.Environ())
		},
		Now: time.Now,
	}
}

// orEnv is the variable's value, or def when it is unset: install.sh reads the same two variables.
func orEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func portFree(addr string) bool {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func diskFree(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
