package sourcedriver

import (
	"bytes"
	"context"
	"fmt"
	"io"
)

// ReadTree is the tree mode: the metadata validation and the base commit's check of ReadTarget, then the listing of the
// base commit's files or the content of the named ones, written to out only when the whole read succeeded. It never
// writes to the project.
func ReadTree(ctx context.Context, ps Paths, a TreeArgs, env []string, out io.Writer) TargetRead {
	if err := ValidateSource(ps.Source); err != nil {
		r := readFailure("validate source metadata", CodeMetadata)
		r.Path = refusedPath(err)
		return r
	}
	d := &driver{ctx: ctx, ps: ps, env: env}
	repo := d.git("--git-dir=" + ps.Source)
	if exit, r := d.readStep("validate pinned object", repo("cat-file", "-e", a.Base+"^{commit}")); r.Code != "" {
		return r
	} else if exit != 0 {
		return readFailure("validate pinned object", CodeBaseMissing)
	}
	var buf bytes.Buffer
	var r TargetRead
	if a.Mode == TreeModeList {
		r = d.treeList(repo, a.Base, &buf)
	} else {
		r = d.treeRead(repo, a, &buf)
	}
	if r.Code == "" {
		out.Write(buf.Bytes())
	}
	return r
}

// TreeMain is uw-target-read in tree mode: the data on stdout and exit 0, or one failure code on stdout and exit 1 (exit
// 2 for a bad argument, before any Git command).
func TreeMain(args []string, ps Paths, path string, stdout, stderr io.Writer) int {
	a, err := ParseTreeArgs(args)
	if err != nil {
		fmt.Fprintln(stdout, CodeArguments)
		fmt.Fprintln(stderr, err)
		return 2
	}
	if r := ReadTree(context.Background(), ps, a, FixedEnv(path), stdout); r.Code != "" {
		fmt.Fprintln(stdout, r.Code)
		fmt.Fprintf(stderr, "uw-target-read: %s: %s"+string(rune(10)), r.Step, r.Code)
		return 1
	}
	return 0
}
