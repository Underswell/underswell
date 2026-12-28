package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// initRepository is block 4: the repository must be absent, is created with no template, and
// its config is read back.
func initRepository(ctx context.Context, r Runner, p recipe) error {
	res, err := r.Run(ctx, p.statRepo())
	if err != nil {
		return err
	}
	seen := strings.TrimSpace(res.Stdout + res.Stderr)
	missing := " '" + repoPath + "': No such file or directory"
	if res.Exit != 1 || seen != "stat: cannot statx"+missing && seen != "stat: cannot stat"+missing {
		return fmt.Errorf("%s is not absent (exit %d: %s); it is not reinitialized", repoPath, res.Exit, seen)
	}
	if _, err := must(ctx, r, "git init", p.init()); err != nil {
		return err
	}
	kind, err := must(ctx, r, "read the config's kind", p.statConfig())
	if err != nil {
		return err
	}
	config, err := must(ctx, r, "read the config", p.catConfig())
	if err != nil {
		return err
	}
	if strings.TrimSpace(kind.Stdout) != "regular file" || config.Stdout != canonicalConfig {
		return errors.New("the repository's config is not the canonical three-key config; it is left as it is")
	}
	return nil
}
