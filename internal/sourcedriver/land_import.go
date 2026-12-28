package sourcedriver

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The writer imports the candidate's objects in three steps. The producer writes the pack to the
// writer's own file in its private tmp, counted against landPackLimit; a scratch index-pack
// --strict, outside the destination, checks that file; only then is the same file imported into the
// destination. A failed destination import has its own tmp_pack_ leftover removed in the same run.

// landPackName is the writer's own pack file in its private tmp; index-pack needs the .pack suffix.
const landPackName = "land.pack"

// errPackOverLimit stops the producer's stream once it passes landPackLimit.
var errPackOverLimit = errors.New("the pack passed the writer's limit")

// landPack is the writer's pack file: it counts the producer's bytes and refuses past the limit.
type landPack struct {
	f        *os.File
	n        int64
	over     bool
	writeErr error
}

func (p *landPack) Write(b []byte) (int, error) {
	if p.n+int64(len(b)) > landPackLimit {
		p.over = true
		return 0, errPackOverLimit
	}
	n, err := p.f.Write(b)
	p.n += int64(n)
	if err != nil {
		p.writeErr = err
	}
	return n, err
}

// failure is the pack's own verdict once the producer ended: past the limit first, then a write or
// close error of the file; "" leaves the verdict to the producer's exit.
func (p *landPack) failure(closeErr error) string {
	switch {
	case p.over:
		return LandCodePackOverLimit
	case p.writeErr != nil || closeErr != nil:
		return LandCodeFailed
	}
	return ""
}

// Removal is one leftover of a failed destination import that the writer removed, or could not
// remove. Path is relative to the destination.
type Removal struct {
	Path    string
	Bytes   int64
	Removed bool
}

// Line is the writer's stderr line for the removal, without the "uw-land: " prefix.
func (r Removal) Line() string {
	if r.Removed {
		return fmt.Sprintf("removed %s %d bytes", r.Path, r.Bytes)
	}
	return "could not remove " + r.Path
}

// leftoverPattern is D2's name of an import's own leftover, directly in objects/pack.
var leftoverPattern = regexp.MustCompile(`^tmp_pack_[A-Za-z0-9]{6}$`)

// importObjects produces, checks and imports the candidate's objects.
func (d *driver) importObjects(cand, dst func(...string) []string, destination string, a LandArgs) LandResult {
	pack := filepath.Join(d.ps.Tmp, landPackName)
	// The writer's own files leave its tmp when the import ends, whatever the outcome: the pack, its
	// index and the reverse index a Git from 2.41 writes beside them. The scratch check's repository
	// is checkPack's own to remove; anything of it a removal misses stays in the writer's private tmp
	// until the container ends.
	defer os.Remove(strings.TrimSuffix(pack, ".pack") + ".rev")
	defer os.Remove(strings.TrimSuffix(pack, ".pack") + ".idx")
	defer os.Remove(pack)
	if r := d.producePack(cand, pack, a); r.Code != "" {
		return r
	}
	if r := d.checkPack(pack, destination); r.Code != "" {
		return r
	}
	before, err := packEntries(destination)
	if err != nil {
		return landFailure("list the destination's packs", LandCodeFailed)
	}
	r := d.importPack(dst, pack)
	if r.Code != "" {
		r.Removals = removeLeftovers(destination, before)
	}
	return r
}

// producePack runs the producer once, writing only to its stdout, into the writer's pack file.
func (d *driver) producePack(cand func(...string) []string, path string, a LandArgs) LandResult {
	const step = "produce the candidate's pack"
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return landFailure(step, LandCodeFailed)
	}
	out := &landPack{f: f}
	c := d.child(step, cand("pack-objects", "--stdout", "--revs", "--threads=1"))
	c.cmd.Stdin, c.cmd.Stdout = strings.NewReader(a.New+"\n"), out
	runErr := c.cmd.Run()
	closeErr := f.Close()
	if d.ctx.Err() != nil {
		return landFailure(step, LandCodeFailed)
	}
	if code := out.failure(closeErr); code != "" {
		return landFailure(step, code)
	}
	return d.objectsVerdict(c, runErr)
}

// checkPack runs the scratch index-pack --strict on the writer's pack file, outside the destination,
// against an empty repository the writer creates in its own tmp for this run and removes after
// (without a repository host Git dies by a signal, finding b1-m2). The scratch repository starts
// where the destination starts: it gets the destination's shallow file, never the candidate's, which
// could hide parents the pack does not bring.
func (d *driver) checkPack(path, destination string) LandResult {
	const step = "check the pack in scratch"
	repo := filepath.Join(d.ps.Tmp, "scratch.git")
	defer os.RemoveAll(repo)
	// Creating the empty repository is the writer's own work: its failure is never the candidate's.
	create := d.child(step, d.git()("init", "-q", "--bare", "--template=", repo))
	exit, r := d.finish(create, create.cmd.Run())
	if r.Code != "" {
		return LandResult{Code: r.Code, Step: step}
	}
	if exit != 0 || copyShallow(destination, repo) != nil {
		return landFailure(step, LandCodeFailed)
	}
	c := d.child(step, d.git("--git-dir="+repo)("index-pack", "--strict", "--threads=1", path))
	return d.objectsVerdict(c, c.cmd.Run())
}

// objectsVerdict judges the producer or the scratch check: a stopped run, diagnostics past the cap
// or a child that did not exit by itself are retryable; Git's own non-zero exit is the refusal.
func (d *driver) objectsVerdict(c *child, err error) LandResult {
	exit, r := d.finish(c, err)
	switch {
	case r.Code != "":
		return LandResult{Code: r.Code, Step: r.Step}
	case exit != 0:
		return landFailure(c.step, LandCodeCandidateObjects)
	}
	return LandResult{}
}

// importPack feeds the checked file, byte for byte, to the destination's index-pack.
func (d *driver) importPack(dst func(...string) []string, path string) LandResult {
	const step = "import objects"
	f, err := os.Open(path)
	if err != nil {
		return landFailure(step, LandCodeFailed)
	}
	defer f.Close()
	c := d.child(step, dst("index-pack", "--stdin", "--strict", "--threads=1"))
	c.cmd.Stdin = io.Reader(f)
	err = c.cmd.Run()
	switch {
	case d.ctx.Err() != nil:
		return landFailure(step, LandCodeFailed)
	case err != nil || c.stdout.truncated() || c.stderr.truncated():
		return landFailure(step, LandCodeImportFailed)
	}
	return LandResult{}
}

// packEntries lists the names directly in the destination's objects/pack.
func packEntries(destination string) (map[string]bool, error) {
	entries, err := os.ReadDir(filepath.Join(destination, "objects", "pack"))
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	return names, nil
}

// removeLeftovers removes the regular files directly in objects/pack whose name is D2's pattern and
// that were not in the listing taken before the import. A removal that fails leaves the file.
func removeLeftovers(destination string, before map[string]bool) []Removal {
	dir := filepath.Join(destination, "objects", "pack")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var removals []Removal
	for _, e := range entries {
		name := e.Name()
		if before[name] || !leftoverPattern.MatchString(name) {
			continue
		}
		full := filepath.Join(dir, name)
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		removals = append(removals, Removal{Path: "objects/pack/" + name, Bytes: info.Size(), Removed: os.Remove(full) == nil})
	}
	return removals
}
