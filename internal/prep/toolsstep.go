package prep

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"underswell/internal/toolchain"
)

// Ensure makes d present in the tools volume at ToolSubpath(d) and gives the archive's sha256. wrapperSum is the
// project's distributionSha256Sum when its wrapper declares one, else "".
func (t *Tools) Ensure(ctx context.Context, d toolchain.Dist, wrapperSum string) (string, error) {
	if !toolName.MatchString(d.Tool) || !toolVersion.MatchString(d.Version) {
		return "", errors.New("prep: the tools step of " + d.Tool + " " + d.Version + ": not a tool and version it takes")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if sum, ok := t.present(ctx, d); ok {
		if wrapperSum != "" && !strings.EqualFold(sum, wrapperSum) {
			return "", errors.New("prep: the tools step of " + d.Tool + " " + d.Version + ": the distribution does not match the wrapper's distributionSha256Sum " + wrapperSum)
		}
		return sum, nil
	}
	return t.install(ctx, d, wrapperSum)
}

// present reads the sum the tool was installed with: its marker, written after its files.
func (t *Tools) present(ctx context.Context, d toolchain.Dist) (string, bool) {
	res, err := t.Docker.Run(ctx, nil, "run", "--rm", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--entrypoint=cat", mount(ToolsVolume, "/t", "", false), t.CoreImage, "/t/"+ToolSubpath(d)+".sha256")
	sum := strings.TrimSpace(res.Stdout)
	return sum, err == nil && res.ExitCode == 0 && sumLine.MatchString(sum)
}

func (t *Tools) install(ctx context.Context, d toolchain.Dist, wrapperSum string) (sum string, err error) {
	id := "t" + t.id()
	work := filepath.Join(t.Dir, "uw-tools-"+id)
	if err = os.Mkdir(work, 0o700); err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	archive := filepath.Join(work, "archive")
	if sum, err = t.fetchArchive(ctx, id, d, wrapperSum, archive); err != nil {
		return "", err
	}
	tree := filepath.Join(work, "tree")
	if err = UnpackTool(d, archive, tree); err != nil {
		return "", err
	}
	return sum, t.store(ctx, d, tree, sum)
}
