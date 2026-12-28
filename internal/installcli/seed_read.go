package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// readBack is block 7 of the recipe, by program: after the seed the repository must be bare, the
// branch a direct ref at the commit of block 1, the config canonical and the entries exactly the
// closed list. It reads only; a volume that fails is left as it is and is not registered.
func readBack(ctx context.Context, r Runner, p recipe) error {
	return seedRefused(readRepository(ctx, r, p))
}

func readRepository(ctx context.Context, r Runner, p recipe) error {
	left := "; the volume " + p.project.Volume() + " is left as it is and the project is not registered"
	bare, err := must(ctx, r, "read whether the repository is bare", p.isBare())
	if err != nil {
		return err
	}
	direct, err := r.Run(ctx, p.symbolic())
	if err != nil {
		return err
	}
	tip, err := must(ctx, r, "read the branch", p.tip())
	if err != nil {
		return err
	}
	config, err := must(ctx, r, "read the config", p.catConfig())
	if err != nil {
		return err
	}
	list, err := must(ctx, r, "list the repository", p.entries())
	if err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(bare.Stdout) != "true":
		return errors.New("the read-back: the repository is not bare" + left)
	case direct.Exit != 1:
		return fmt.Errorf("the read-back: %s is not a direct ref (symbolic-ref exit %d)%s", p.project.Ref, direct.Exit, left)
	case strings.TrimSpace(tip.Stdout) != p.project.BaseCommit:
		return fmt.Errorf("the read-back: %s is not the commit %s%s", p.project.Ref, p.project.BaseCommit, left)
	case config.Stdout != canonicalConfig:
		return errors.New("the read-back: the config is not canonical" + left)
	}
	if extra := unlisted(list.Stdout, p.project.Ref); extra != "" {
		return fmt.Errorf("the read-back: the repository's entries are not the closed list (%s)%s", extra, left)
	}
	return nil
}
