// Package planner is the Planner product's content checks: each entry's input through the product
// that takes it, and the replay of quoted edits.
package planner

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/plan"
	"underswell/products/tdd"
)

// The kinds of entry the Planner writes.
const (
	KindQuoted = "quoted"
	KindOpen   = "open-tdd"
)

// Check returns every refusal of the plan files dir: the core's shape checks, then Content.
func Check(dir map[string][]byte, ownerPaths, decisions []string) []string {
	return CheckAt(dir, ownerPaths, decisions, "", nil)
}

// CheckAt is Check with the task's base commit and its tree, each path's digest there: the plan's base must be
// commit, and ContentAt reads the plan's base from tree. A nil tree is Check.
func CheckAt(dir map[string][]byte, ownerPaths, decisions []string, commit string, tree map[string]string, open ...bool) []string {
	p, refusals := plan.Shape(dir, ownerPaths, decisions)
	if len(refusals) > 0 {
		return refusals
	}
	if tree != nil && p.Base != commit {
		return []string{fmt.Sprintf("base %s is not the task's base commit %s", p.Base, commit)}
	}
	return ContentAt(p, dir, tree, open...)
}

// P1d: Content checks inputs, base digests and quoted edits. (checked) PLD3: Content derives each "derived" base and
// resolves each placeholder. (checked) A quoted entry may be the Rust lander's, which joins the open entries' one
// workflow as rust; Go's quoted entries stay outside that check.
func Content(p plan.Plan, dir map[string][]byte) []string {
	return ContentAt(p, dir, nil)
}

// ContentAt is Content with the base commit's tree (PLANNER-BASE-COPY): a path with no _base copy has its digest there
// (absent when tree lacks it), so an open entry needs no copy, and a copy that is not the tree's bytes is refused, so a
// stale or partial copy cannot pass. A nil tree is Content's view: a path with no copy is absent. open is the open
// Planner's: an open-tdd entry may carry the open input, whose test file may exist and whose bases are the files it
// will change as far as known, at least that one.
func ContentAt(p plan.Plan, dir map[string][]byte, tree map[string]string, open ...bool) []string {
	derivedBases := p.Derive(dir)
	var refusals []string
	sum := func(text string) string {
		return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(text)))
	}
	paths := func(files map[string]string) []string {
		keys := make([]string, 0, len(files))
		for path := range files {
			keys = append(keys, path)
		}
		slices.Sort(keys)
		return keys
	}
	current := map[string]string{}
	atBase := map[string]string{} // the tree's digest of a path with no copy
	pending := map[string]bool{}
	chain := p.Chain()
	for _, e := range chain {
		for path := range e.Bases {
			if raw, ok := dir[plan.BaseFile(path)]; ok {
				current[path] = string(raw)
			} else if digest, ok := tree[path]; ok {
				atBase[path] = digest
			}
		}
	}
	for _, path := range paths(current) {
		want, ok := tree[path]
		if !ok {
			want = plan.Absent
		}
		if tree != nil && sum(current[path]) != want {
			refusals = append(refusals, fmt.Sprintf("%s is not the base commit's bytes of %q (%s there)", plan.BaseFile(path), path, want))
		}
	}
	files := make([]string, 0, len(dir))
	for file := range dir {
		files = append(files, file)
	}
	slices.Sort(files)
	workflow := ""
	for _, e := range chain {
		bases := make(map[string]string, len(e.Bases))
		for path, digest := range e.Bases {
			if digest == plan.Derived {
				digest = derivedBases[e.Label][path]
				if at, ok := atBase[path]; ok && digest == plan.Absent {
					digest = at
				}
			}
			bases[path] = digest
		}
		e.Bases = bases
		refuse := func(format string, args ...any) {
			refusals = append(refusals, fmt.Sprintf("entry %q: %s", e.Label, fmt.Sprintf(format, args...)))
		}
		basePaths := paths(e.Bases)
		for _, path := range basePaths {
			if pending[path] {
				if e.Kind != KindOpen || e.Bases[path] != plan.Pending {
					refuse("path %q written by an earlier open entry requires an open entry and pending", path)
				}
				continue
			}
			want, ok := atBase[path]
			if text, copied := current[path]; copied {
				want = sum(text)
			} else if !ok {
				want = plan.Absent
			}
			if e.Bases[path] != want {
				refuse("base digest for %q is %q; want %q", path, e.Bases[path], want)
			}
		}
		raw, err := plan.Resolve(dir, e.Label, dir[plan.InputFile(e.Label)])
		switch e.Kind {
		case KindQuoted:
			var input tdd.ExpectedFiles
			var language string
			if err == nil {
				input, language, err = tdd.DecodeQuotedInput(raw)
			}
			if err == nil && language != "" && workflow != "" && language != workflow {
				refuse("input selects workflow %s after %s; one server runs one image", language, workflow)
			} else if err == nil && language != "" {
				workflow = language
			}
			if err != nil {
				refuse("input: %v", err)
			} else {
				for _, path := range basePaths {
					if _, ok := input.Files[path]; !ok {
						refuse("input is missing bases path %q", path)
					}
				}
				for _, path := range paths(input.Files) {
					if _, ok := e.Bases[path]; !ok {
						refuse("input path %q is not in bases", path)
					}
				}
			}
			blocks := map[string]bool{}
			var block []string
			for _, line := range strings.Split(string(dir[plan.FenceFile(e.Label)]), "\n") {
				if strings.HasPrefix(line, "    ") {
					block = append(block, line[4:])
				} else if len(block) != 0 {
					blocks[strings.Join(block, "\n")] = true
					block = nil
				}
			}
			if len(block) != 0 {
				blocks[strings.Join(block, "\n")] = true
			}
			replayed := map[string]string{}
			for _, path := range basePaths {
				replayed[path] = current[path]
			}
			if len(e.Edits) == 0 {
				refuse("quoted entry has no edits")
			}
			for i, edit := range e.Edits {
				if _, ok := e.Bases[edit.Path]; !ok {
					refuse("edit %d path %q is not in bases", i+1, edit.Path)
				}
				for _, text := range []string{edit.Old, edit.New} {
					if text != "" && !blocks[strings.TrimSuffix(text, "\n")] {
						refuse("edit %d text for %q is not a quoted block", i+1, edit.Path)
					}
				}
				text := replayed[edit.Path]
				if edit.Old == "" {
					replayed[edit.Path] = edit.New
					continue
				}
				at := strings.Index(text, edit.Old)
				if at < 0 || strings.Contains(text[at+1:], edit.Old) {
					refuse("edit %d old text for %q must occur exactly once", i+1, edit.Path)
					continue
				}
				replayed[edit.Path] = text[:at] + edit.New + text[at+len(edit.Old):]
			}
			for _, path := range basePaths {
				raw, ok := dir[plan.AfterFile(e.Label, path)]
				if !ok {
					refuse("missing after file for %q", path)
					continue
				}
				text := string(raw)
				if replayed[path] != text {
					refuse("replayed content for %q differs from its after file", path)
				}
				if err == nil && input.Files[path] != sum(text) {
					refuse("after digest for %q differs from its expected sum", path)
				}
				current[path] = text
			}
		case KindOpen:
			var input tdd.Input
			var key string
			if err == nil && len(open) != 0 && tdd.IsOpenInput(raw) {
				input, err = tdd.DecodeOpenInput(raw)
				key = openKey
			} else if err == nil {
				input, key, err = tdd.DecodeAnyInput(raw)
			}
			if err == nil && workflow != "" && key != workflow {
				refuse("input selects workflow %s after %s; one server runs one image", key, workflow)
			} else if err == nil {
				workflow = key
			}
			if err != nil {
				refuse("input: %v", err)
			} else if key == openKey {
				if _, ok := e.Bases[input.TestPaths[0]]; !ok {
					refuse("bases is missing the test file %q", input.TestPaths[0])
				}
			} else {
				wanted := map[string]string{}
				for _, path := range input.TestPaths {
					wanted[path] = ""
					_, exists := current[path]
					if _, there := atBase[path]; exists || there || pending[path] {
						refuse("test path %q must be absent before the entry", path)
					}
				}
				for _, path := range input.Implementation {
					wanted[path] = ""
				}
				for _, path := range paths(wanted) {
					if _, ok := e.Bases[path]; !ok {
						refuse("bases is missing input path %q", path)
					}
				}
				for _, path := range basePaths {
					if _, ok := wanted[path]; !ok {
						refuse("bases path %q is not in the input", path)
					}
				}
			}
			if len(e.Edits) != 0 {
				refuse("open entry has edits")
			}
			for _, path := range basePaths {
				pending[path] = true
			}
		default:
			if err != nil {
				refuse("input: %v", err)
			}
			refuse("unsupported kind %q", e.Kind)
		}
		prefix := e.Label + "/after/"
		for _, file := range files {
			if !strings.HasPrefix(file, prefix) || !strings.HasSuffix(file, ".txt") {
				continue
			}
			path := strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".txt")
			if e.Kind == KindOpen {
				refuse("open entry has after file %q", file)
			} else if e.Kind == KindQuoted {
				if _, ok := e.Bases[path]; !ok {
					refuse("after file %q is not in bases", file)
				}
			}
		}
	}
	return refusals
}

// P2c: CheckRepository checks every plan under root/plans/. (checked)
func CheckRepository(root string) []string {
	if info, err := os.Stat(filepath.Join(root, "go.mod")); err != nil || !info.Mode().IsRegular() {
		return []string{"not the module root: root must hold go.mod"}
	}
	entries, err := os.ReadDir(filepath.Join(root, "plans"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return []string{fmt.Sprintf("plans: %v", err)}
	}
	if len(entries) == 0 {
		return nil
	}
	ownerRaw, ownerErr := os.ReadFile(filepath.Join(root, "products", "owner-paths.txt"))
	var ownerPaths []string
	for _, line := range strings.Split(string(ownerRaw), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			path, _, _ := strings.Cut(line, "\t")
			ownerPaths = append(ownerPaths, path)
		}
	}
	var decisions []string
	var ledgerErr error
	if ownerErr == nil {
		ledgers, err := filepath.Glob(filepath.Join(root, "docs", "decisions", "ledger-*.md"))
		ledgerErr = err
		decisionForm := regexp.MustCompile(`^- L[0-9]+\. ([0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]+)-`)
		for _, ledger := range ledgers {
			raw, err := os.ReadFile(ledger)
			if err != nil {
				ledgerErr = err
				break
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if match := decisionForm.FindStringSubmatch(line); match != nil {
					decisions = append(decisions, match[1])
				}
			}
		}
	}
	var refusals []string
	for _, entry := range entries {
		prefix := "plans/" + entry.Name() + ": "
		if !entry.IsDir() {
			refusals = append(refusals, prefix+"not a directory")
			continue
		}
		if !inputPlanForm.MatchString(entry.Name()) {
			refusals = append(refusals, prefix+"invalid plan id")
			continue
		}
		if os.IsNotExist(ownerErr) {
			refusals = append(refusals, prefix+"the owner paths are not recorded (products/owner-paths.txt)")
			continue
		}
		if ownerErr != nil {
			refusals = append(refusals, fmt.Sprintf("%sproducts/owner-paths.txt: %v", prefix, ownerErr))
			continue
		}
		if ledgerErr != nil {
			refusals = append(refusals, fmt.Sprintf("%sdecisions: %v", prefix, ledgerErr))
			continue
		}
		dir := map[string][]byte{}
		planRoot := filepath.Join(root, "plans", entry.Name())
		refusalsBeforeWalk := len(refusals)
		err := filepath.WalkDir(planRoot, func(path string, file fs.DirEntry, walkErr error) error {
			rel, err := filepath.Rel(planRoot, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if walkErr != nil {
				refusals = append(refusals, fmt.Sprintf("%s%s: %v", prefix, rel, walkErr))
				return nil
			}
			if file.IsDir() {
				return nil
			}
			if !file.Type().IsRegular() {
				refusals = append(refusals, prefix+rel+": not a regular file")
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				refusals = append(refusals, fmt.Sprintf("%s%s: %v", prefix, rel, err))
				return nil
			}
			dir[rel] = raw
			return nil
		})
		if err != nil {
			refusals = append(refusals, fmt.Sprintf("%s%v", prefix, err))
		}
		if len(refusals) == refusalsBeforeWalk {
			for _, refusal := range Check(dir, ownerPaths, decisions) {
				refusals = append(refusals, prefix+refusal)
			}
		}
	}
	return refusals
}
