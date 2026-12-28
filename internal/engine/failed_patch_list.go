package engine

import (
	"strconv"
	"strings"

	"underswell/internal/redact"
)

// classify reads git's numstat (-z, no renames) into p: the changed files counted, the text files whose diff is read, and the
// binary and large files to list. cut says the list itself was cut by the read.
func (p *patchEntry) classify(numstat string, cut bool) (texts []string, listed []patchOmitted) {
	for _, rec := range strings.Split(numstat, nul) {
		fields := strings.SplitN(rec, tab, 3)
		if len(fields) != 3 {
			continue
		}
		if p.Files++; p.Files > patchMaxFiles {
			p.OmittedMore++
			continue
		}
		add, _ := strconv.Atoi(fields[0])
		del, _ := strconv.Atoi(fields[1])
		switch {
		case fields[0] == "-":
			listed = append(listed, patchOmitted{Path: fields[2], Why: "binary"})
		case add+del > PatchFileLines:
			listed = append(listed, patchOmitted{Path: fields[2], Why: "large"})
		default:
			texts = append(texts, fields[2])
		}
	}
	if cut {
		p.OmittedMore++
	}
	if len(listed) > patchListed {
		p.OmittedMore += len(listed) - patchListed
		listed = listed[:patchListed]
	}
	return texts, listed
}

// list adds the files to list to p with their sizes, read from git's ls-tree (-l -z) of the final commit; a file the tree does not
// hold (a deleted one) has none.
func (p *patchEntry) list(listed []patchOmitted, lsTree string) {
	size := map[string]int64{}
	for _, rec := range strings.Split(lsTree, nul) {
		meta, path, ok := strings.Cut(rec, tab)
		if f := strings.Fields(meta); ok && len(f) == 4 {
			if n, err := strconv.ParseInt(f[3], 10, 64); err == nil {
				size[path] = n
			}
		}
	}
	for _, o := range listed {
		if n, ok := size[o.Path]; ok {
			o.Size = &n
		}
		o.Path, _ = redact.Text(plain(o.Path))
		p.Omitted = append(p.Omitted, o)
	}
}
