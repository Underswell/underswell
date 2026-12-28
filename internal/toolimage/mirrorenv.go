package toolimage

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"underswell/internal/sandbox"
)

// EnvDocker is a Docker that can also run a command with exactly the environment it is given and none of its own: the only
// way a mirror pull reaches docker, so that nothing of the engine's environment (DOCKER_AUTH_CONFIG, DOCKER_CONFIG, a PATH
// that finds a credential helper) takes part. A Docker that cannot is refused for a mirror pull.
type EnvDocker interface {
	Docker
	RunEnv(ctx context.Context, stdin io.Reader, env []string, args ...string) (sandbox.Result, error)
}

var errNoEnv = errors.New("toolimage: the docker port cannot run a command with a controlled environment, so the image mirror is not used")

// realPlace is the engine's user's: $XDG_RUNTIME_DIR, /dev/shm, the user id, statfs and os.RemoveAll.
func realPlace() pullPlace {
	rt, _ := os.LookupEnv("XDG_RUNTIME_DIR")
	return pullPlace{runtime: rt, shm: "/dev/shm", uid: os.Geteuid()}
}

// pullEnv is the whole environment of a mirror pull's docker command: the private directory as the docker configuration,
// as the home and as the path (it holds config.json alone, so no docker-credential-* helper is found), and only the
// variables that name the daemon, copied from get (the engine's own). DOCKER_AUTH_CONFIG, DOCKER_CONFIG, DOCKER_CONTEXT
// and every other variable are left out.
func pullEnv(dir string, get func(string) (string, bool)) []string {
	env := []string{"DOCKER_CONFIG=" + dir, "HOME=" + dir, "PATH=" + dir}
	for _, k := range []string{"DOCKER_API_VERSION", "DOCKER_CERT_PATH", "DOCKER_HOST", "DOCKER_TLS", "DOCKER_TLS_VERIFY"} {
		if v, ok := get(k); ok && v != "" && !strings.Contains(v, nl) && !strings.Contains(v, string(rune(0))) {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func mirrorEnv(dir string) []string { return pullEnv(dir, os.LookupEnv) }
