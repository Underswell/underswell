package tdd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
)

// observerLibtest runs the Rust test binaries the build step listed (G2; design section 3.3): from cargo's JSON
// messages only compiler-artifact messages whose profile.test is true and that have an executable (a line that is not
// JSON, such as a proc-macro's print, is skipped); each binary runs in its manifest's directory as /usr/bin/env
// <--run-env values> <binary> --format json -Z unstable-options, its stdout alone is its report (its stderr goes to the
// driver's), and its exit status goes to LibtestFile (a signal death is -1, neither 0 nor 101). The package is the
// target's source path relative to r.Root; a source path or a manifest that is not clean and under r.Root is an error.
// Binaries run sorted by source path.
func observerLibtest(a ObserverArgs, sys ObserverSystem, r observerReport) ([]VitestFile, error) {
	root := r.Root
	type binary struct{ src, dir, exe string }
	var bins []binary
	for _, line := range strings.Split(string(r.Stdout), profileNL) {
		var m map[string]json.RawMessage
		_ = json.Unmarshal([]byte(line), &m)
		var reason, exe, manifest string
		var target, profile map[string]json.RawMessage
		var test bool
		var src string
		_ = json.Unmarshal(m["reason"], &reason)
		_ = json.Unmarshal(m["executable"], &exe)
		_ = json.Unmarshal(m["manifest_path"], &manifest)
		_ = json.Unmarshal(m["target"], &target)
		_ = json.Unmarshal(m["profile"], &profile)
		_ = json.Unmarshal(profile["test"], &test)
		_ = json.Unmarshal(target["src_path"], &src)
		if reason != "compiler-artifact" || !test || exe == "" {
			continue
		}
		rel, ok := strings.CutPrefix(src, root+"/")
		if !ok || path.Clean(rel) != rel || rel == ".." || strings.HasPrefix(rel, "../") || path.Clean(manifest) != manifest || !strings.HasPrefix(manifest, root+"/") {
			return nil, fmt.Errorf("the test target %q or its manifest %q is outside %s", src, manifest, root)
		}
		bins = append(bins, binary{rel, path.Dir(manifest), exe})
	}
	sort.SliceStable(bins, func(i, j int) bool { return bins[i].src < bins[j].src })
	var files []VitestFile
	for _, b := range bins {
		argv := append(append([]string{"/usr/bin/env"}, a.RunEnv...), b.exe, "--format", "json", "-Z", "unstable-options")
		var out bytes.Buffer
		code, err := sys.Run(b.dir, argv, &out, r.Stderr)
		if err != nil {
			return nil, fmt.Errorf("the test binary of %s did not run: %v", b.src, err)
		}
		files = append(files, LibtestFile(b.src, out.Bytes(), code))
	}
	return files, nil
}
