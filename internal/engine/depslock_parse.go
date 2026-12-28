package engine

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var depsLsLine = regexp.MustCompile("^100644 blob ([0-9a-f]{40})" + tab + "(package[.]json|package-lock[.]json)$")

// the other entries git lists for the two names (an executable, a symlink, a tree, a gitlink): a refusal; any other record is an error
var depsLsOther = regexp.MustCompile("^(100755 blob|120000 blob|040000 tree|160000 commit) [0-9a-f]{40}" + tab + "(package[.]json|package-lock[.]json)$")
var depsObjectID = regexp.MustCompile("^[0-9a-f]{40}$")
var depsIDLine = regexp.MustCompile("^[0-9a-f]{40}" + newline + "$")
var depsParentsLine = regexp.MustCompile("^[0-9a-f]{40}( [0-9a-f]{40})*" + newline + "$")

// depsBlob reads one blob; bytes that do not hash to the id they were asked by are an error.
func (e *Engine) depsBlob(ctx context.Context, a *attempt, cap int, id string) ([]byte, error) {
	b, err := e.depsGit(ctx, a, cap, "cat-file", "blob", id)
	if err == nil && depsBlobID(b) != id {
		err = fmt.Errorf("git cat-file: the %d bytes read are not blob %s", len(b), id)
	}
	return b, err
}

// depsBlobID is the git object id of a blob holding b.
func depsBlobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d%s", len(b), nul)
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// depsChanged lists the paths that differ between two commits.
func (e *Engine) depsChanged(ctx context.Context, a *attempt, from, to string) ([]string, error) {
	out, err := e.depsGit(ctx, a, depsListCap, "diff", "--name-only", "-z", "--no-renames", from, to)
	if err != nil {
		return nil, err
	}
	return depsRecords("diff", out)
}

// depsRecords splits output into its records: none, or non-empty records that each end in a NUL.
func depsRecords(cmd string, out []byte) ([]string, error) {
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, fmt.Errorf("git %s: the output does not end in a NUL", cmd)
	}
	recs := strings.Split(string(out[:len(out)-1]), nul)
	if slices.Contains(recs, "") {
		return nil, fmt.Errorf("git %s: the output holds an empty record", cmd)
	}
	return recs, nil
}

// depsLine is the one line of output: it matches re (which ends in the newline) exactly, or it is an error.
func depsLine(cmd, what string, out []byte, re *regexp.Regexp) (string, error) {
	if !re.Match(out) {
		return "", fmt.Errorf("git %s: the output %q is not %s", cmd, out, what)
	}
	return strings.TrimSuffix(string(out), newline), nil
}
