package prep

import (
	"slices"
	"strings"

	"underswell/internal/evidence"
)

// Outcome is what a preparation run gives: the key and the cache volume, the cache's entries, size and both digests,
// the hosts the deps proxy denied, the recipe's exit code, its output as uw-prep redacted it, and its seconds.
type Outcome struct {
	Key, Volume       string
	Entries           []Entry
	Size              int64
	Content, Artifact string
	Denied            map[string]int
	Exit              int
	Stdout, Stderr    string
	Seconds           float64
}

// Record is the dependency-preparation entry of a successful run of r (pkg-dyn-ev): the key and the volume, what
// the key covers, the inputs as MODE BLOB PATH sorted by path, both digests, the artifact count (resolver
// bookkeeping not counted), the size, the seconds, the exit code, the denied hosts, the excluded packages and the
// notices. Slice 1 uses no package source, so Sources is empty.
func (o Outcome) Record(r Run) evidence.DependencyPreparation {
	p := evidence.DependencyPreparation{Key: o.Key, Volume: o.Volume, Ecosystem: r.In.Ecosystem, BuildTool: r.In.Tool,
		BuildToolVersion: r.In.ToolVersion, ToolSHA256: r.ToolSHA256, Recipe: r.Recipe.Version, SourcesRevision: r.In.SourcesRevision,
		ContentDigest: o.Content, ArtifactDigest: o.Artifact, Inputs: []string{}, Sources: []string{},
		Excluded: append([]string{}, r.Excluded...), Notices: append([]string{}, r.Notices...), Denied: map[string]int{},
		Artifacts: artifacts(o.Entries), Exit: o.Exit, SizeBytes: o.Size, Seconds: o.Seconds}
	files := slices.Clone(r.In.Files)
	slices.SortFunc(files, func(x, y File) int { return strings.Compare(x.Path, y.Path) })
	for _, f := range files {
		p.Inputs = append(p.Inputs, f.Mode+" "+f.Blob+" "+f.Path)
	}
	if n := goDroppedLine(o.Stdout); r.In.Ecosystem == "go" && n != "" {
		p.Notices = append(p.Notices, n)
	}
	for h, n := range o.Denied {
		p.Denied[h] = n
	}
	return p
}

// goDroppedLine is the line naming the left out modules that uw-prep prints after the recipe, so the last line of its
// output, without its "uw-prep: " start; "" when the output does not end in such a line of bounded length.
func goDroppedLine(stdout string) string {
	const start = "uw-prep: "
	i := strings.LastIndex(stdout, start+goDroppedHead)
	if i < 0 {
		return ""
	}
	line, rest, ended := strings.Cut(stdout[i+len(start):], nl)
	if !ended || rest != "" || len(line) > 9000 {
		return ""
	}
	return line
}
