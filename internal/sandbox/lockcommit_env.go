package sandbox

import "fmt"

// LockEnvGitGlobal is the one variable the engine may add to the lock-commit helper's environment: git reads no global
// configuration. The helper's environment is part of its isolation, so the list is closed.
const LockEnvGitGlobal = "GIT_CONFIG_GLOBAL=/dev/null"

// checkLockEnv refuses every environment but nothing, or LockEnvGitGlobal once.
func checkLockEnv(env []string) error {
	if len(env) == 0 || (len(env) == 1 && env[0] == LockEnvGitGlobal) {
		return nil
	}
	return fmt.Errorf("lock commit: the helper environment %q is neither empty nor exactly %s", env, LockEnvGitGlobal)
}

// lockEnvFlags are the container flags of an environment checkLockEnv accepted.
func lockEnvFlags(env []string) []string {
	var flags []string
	for _, e := range env {
		flags = append(flags, "--env="+e)
	}
	return flags
}
