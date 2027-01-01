package installcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"underswell/internal/openimage"
)

// proxyFacts is how the login proxy is known: it has no label.
var proxyFacts = openimage.Fact{Format: "{{.HostConfig.NetworkMode}} {{json .Config.Cmd}}",
	Want: loginNet + ` ["--allowlist","/allowlist","--listen",":3128"]`}

// openProxy creates the internal network, starts the proxy on it and connects the proxy, and
// only the proxy, to the outside. One command at a time has it: done removes it and lets it go.
// What an interrupted login left under the two names is removed first, and what a failed opening
// made is removed at once.
func openProxy(ctx context.Context, std IO, env Env, image string) (done func(), err error) {
	unlock, err := holdProxy(env.StateDir)
	if err != nil {
		return func() {}, err
	}
	done = func() {
		defer unlock()
		if err := closeProxy(ctx, env); err != nil {
			fmt.Fprintln(std.Stdout, "note: the login proxy may be left:", err)
		}
	}
	if err := closeProxy(ctx, env); err != nil {
		unlock()
		return func() {}, err
	}
	for _, step := range []struct {
		what string
		c    Cmd
	}{
		{"create the login network", docker("network", "create", "--internal", loginNet)},
		{"start the login proxy", proxyCmd(image)},
		{"connect the login proxy", docker("network", "connect", "bridge", loginProxy)},
	} {
		if _, err := must(ctx, env.Runner, step.what, step.c); err != nil {
			done()
			return func() {}, err
		}
	}
	return done, nil
}

// holdProxy is the lock of the one login proxy: a sign-in and a session check never share it.
func holdProxy(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "login-proxy.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another command is signing in or checking a session: run this one again after it")
	}
	return func() { f.Close() }, nil
}

// closeProxy removes the proxy and the network, also after ctx ended. Nothing else is
// removed: the session volume is never touched here.
func closeProxy(ctx context.Context, env Env) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readLimit)
	defer cancel()
	id, err := openimage.Container(ctx, openDaemon(env), loginProxy, proxyFacts)
	if err != nil {
		return err
	}
	if id != "" {
		if _, err := must(ctx, env.Runner, "remove the login proxy", docker("rm", "--force", id)); err != nil {
			return err
		}
	}
	res, err := env.Runner.Run(ctx, docker("network", "rm", loginNet))
	if err == nil && res.Exit != 0 && !strings.Contains(res.Stderr, "not found") {
		err = fmt.Errorf("remove the login network exited %d: %s", res.Exit, lastLine(res.Stderr))
	}
	return err
}
