package installcli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// resolveFolder is the folder with its symbolic links resolved. A new registration keeps that path, so a link changed
// later is not followed.
func resolveFolder(env Env, folder string) (string, error) {
	resolve := env.Resolve
	if resolve == nil {
		resolve = filepath.EvalSymlinks
	}
	resolved, err := resolve(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", typedRefusal("not_work_tree", fmt.Errorf("%s is not a Git work tree: give the folder of an existing repository", folder))
	case err != nil:
		return "", typedRefusal("folder_refused", fmt.Errorf("the folder cannot be resolved: %w", err))
	}
	return resolved, nil
}

// composable refuses, for a new registration, a path the composition's parser would change or reject.
func composable(folder string) error {
	bad := !utf8.ValidString(folder) || strings.ContainsFunc(folder, func(c rune) bool {
		return unicode.IsControl(c) || c == 0x2028 || c == 0x2029 || c == 0xfeff || c&0xfffe == 0xfffe
	})
	if bad {
		return typedRefusal("folder_unmountable", errors.New("the folder's path holds a control character, a line separator or a character the composition cannot carry"))
	}
	return nil
}

// validated asks the composition's own parser about the composition with the project, before anything is created.
func validated(ctx context.Context, env Env, project Registration) error {
	if err := composable(project.Folder); err != nil {
		return err
	}
	text, err := Compose(env.Images, env.Socket, &project)
	if err != nil {
		return err
	}
	_, err = must(ctx, env.Runner, "validate the composition", composeCmd(text, "config", "--quiet"))
	return err
}
