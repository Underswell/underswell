package installcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"underswell/internal/newer"
)

var effectiveUser = os.Geteuid // root is refused

// fetchNewest is underswell upgrade with no version and no open upgrade (design B1): it finds the newest
// published release and places it. It answers that release, or "" when there is nothing to upgrade to.
// It holds the upgrade's lock while it looks and fetches, and lets it go before the release's own command takes it.
func fetchNewest(ctx context.Context, std IO, env Env) (string, error) {
	if effectiveUser() == 0 {
		return "", errors.New("underswell upgrade is run by the account that installed Underswell, not by root: nothing was changed")
	}
	p, _, err := installedRelease(ctx, env)
	if err != nil {
		return "", err
	}
	v := p.Text["VERSION"]
	if url := p.Text["URL"]; !strings.HasPrefix(url, newer.Releases+"/download/") {
		return "", fmt.Errorf("%s was not installed from the public releases (its address: %s): name the version, underswell upgrade VERSION", v, url)
	}
	// Without a command install.sh would make the link itself: a switch with no upgrade.
	if _, err := os.Lstat(env.Link); err != nil {
		return "", fmt.Errorf("there is no command at %s: nothing was changed; name the version, underswell upgrade VERSION", env.Link)
	}
	unlock, err := holdLock(env.StateDir)
	if err != nil {
		return "", err
	}
	defer unlock()
	next, err := newestPublished(ctx, env)
	if err != nil {
		return "", err
	}
	if !newer.Later(v, next) {
		_, registered, err := LoadRegistration(env.StateDir)
		if err != nil {
			return "", err
		}
		up, err := serves(ctx, env, registered)
		if err != nil {
			return "", err
		}
		if !up { // an upgrade that was cut after its switch, or a stopped installation: the start is what is left
			fmt.Fprintf(std.Stdout, "You have %s and the newest published version is %s, and it is not running: it is started now\n", v, next)
			unlock()
			return "", startInstalled(ctx, std, env, v)
		}
		fmt.Fprintf(std.Stdout, "You have %s and the newest published version is %s: nothing to do\n", v, next)
		return "", nil
	}
	fmt.Fprintf(std.Stdout, "%s is out; this is %s. What changes: %s/tag/%s\n", next, v, newer.Releases, next)
	if err := fetchRelease(ctx, std, env, v, next); err != nil {
		return "", err
	}
	return next, nil
}

// startInstalled is underswell up of the installed release v, with its console: no journal.
func startInstalled(ctx context.Context, std IO, env Env, v string) error {
	if err := switchConsole(std, &env, v); err != nil {
		return err
	}
	if handed, err := handToRelease(env, v, []string{"up"}); handed || err != nil {
		return err
	}
	env.Terminal = nil // as at the end of an upgrade: no setup wizard, and the page's key stays
	env.upgrading = true
	return up(ctx, std, env)
}
