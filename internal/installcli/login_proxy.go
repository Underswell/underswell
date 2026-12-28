package installcli

import (
	"context"
	"fmt"

	"underswell/internal/openimage"
)

// proxyFacts is how the login proxy is known: it has no label.
var proxyFacts = openimage.Fact{Format: "{{.HostConfig.NetworkMode}} {{json .Config.Cmd}}",
	Want: loginNet + ` ["--allowlist","/allowlist","--listen",":3128"]`}

// openProxy creates the internal network, starts the proxy on it and connects the proxy, and
// only the proxy, to the outside. What an interrupted login left under the two names is
// removed first.
func openProxy(ctx context.Context, std IO, env Env, image string) (done func(), err error) {
	done = func() {}
	if err := closeProxy(ctx, env); err != nil {
		return done, err
	}
	done = func() {
		if err := closeProxy(ctx, env); err != nil {
			fmt.Fprintln(std.Stdout, "note: the login proxy may be left:", err)
		}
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
			return done, err
		}
	}
	return done, nil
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
		env.Runner.Run(ctx, docker("rm", "--force", id))
	}
	env.Runner.Run(ctx, docker("network", "rm", loginNet))
	return nil
}
