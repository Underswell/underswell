package tdd

import (
	"maps"
	"path"
	"slices"
	"strings"
)

// Protected links (design every-tree, section 3): a protected path protects itself, every link on its way and the file
// it ends at inside the tree, so a file cannot be changed behind the link that the gates compare.

// The bounds of following: the links of one path, and the other names of one file.
const (
	maxLinkHops = 40
	maxAliases  = 256
)

// followLinks resolves name by the links of tree: the links passed, and where it ends ("" is the root). A target that
// is absolute or leaves the tree, or more than maxLinkHops links, is not ok. A target that is not there is.
func followLinks(tree map[string]ManifestEntry, name string) (via []string, to string, ok bool) {
	pending := strings.Split(name, "/")
	var done []string
	for len(pending) > 0 {
		c := pending[0]
		pending = pending[1:]
		switch c {
		case "", ".":
		case "..":
			if len(done) == 0 {
				return via, "", false
			}
			done = done[:len(done)-1]
		default:
			done = append(done, c)
			cur := strings.Join(done, "/")
			e := tree[cur]
			if e.Mode != ModeSymlink {
				continue
			}
			if len(via) == maxLinkHops || path.IsAbs(e.SymlinkTarget) {
				return via, "", false
			}
			via, done = append(via, cur), done[:len(done)-1]
			pending = append(strings.Split(e.SymlinkTarget, "/"), pending...)
		}
	}
	return via, strings.Join(done, "/"), true
}

// below is name's path inside dir, "" for dir itself.
func below(name, dir string) (string, bool) {
	switch {
	case dir == "" || name == dir:
		return strings.TrimPrefix(strings.TrimPrefix(name, dir), "/"), true
	case strings.HasPrefix(name, dir+"/"):
		return name[len(dir)+1:], true
	}
	return "", false
}

// guarded widens own, the paths a gate protects, by the links of its reference tree. It looks a link up by where it
// ends and follows a link's own way only when a name on it is asked: ask it about changed entries alone.
func guarded(tree map[string]ManifestEntry, own func(string) bool) func(string) bool {
	type link struct {
		at, to string
		via    []string
		ok     bool
	}
	var links []link
	byTo, onWay := map[string][]int{}, map[string][]int{}
	for p, e := range tree {
		if e.Mode != ModeSymlink {
			continue
		}
		via, to, ok := followLinks(tree, p)
		n := len(links)
		links = append(links, link{p, to, via, ok})
		way := append(slices.Clone(via), p)
		if ok {
			byTo[to], way = append(byTo[to], n), append(way, to)
		}
		for _, name := range way {
			onWay[name] = append(onWay[name], n)
		}
	}
	// reaches: own holds for name or for a name that links give it, each link once, so that a link to its own folder
	// ends. Too many names protect it.
	reached := map[string]bool{}
	reaches := func(name string) (found bool) {
		if found, ok := reached[name]; ok {
			return found
		}
		defer func() { reached[name] = found }()
		type alias struct {
			name string
			used []int
		}
		names, seen := []alias{{name: name}}, map[string]bool{name: true}
		for i := 0; i < len(names); i++ {
			if own(names[i].name) {
				return true
			}
			// The links that end at the name or at a folder above it, the root first.
			name := names[i].name
			for cut := 0; cut <= len(name); cut++ {
				if cut != 0 && cut != len(name) && name[cut] != '/' {
					continue
				}
				rel, _ := below(name, name[:cut])
				for _, n := range byTo[name[:cut]] {
					if a := path.Join(links[n].at, rel); !seen[a] && !slices.Contains(names[i].used, n) {
						if len(names) == maxAliases {
							return true
						}
						names, seen[a] = append(names, alias{a, append(slices.Clone(names[i].used), n)}), true
					}
				}
			}
		}
		return false
	}
	// A link is used when the gate protects its name or a name that it gives to an entry of the tree.
	var entries []string
	used := map[int]bool{}
	uses := func(n int) bool {
		if u, ok := used[n]; ok {
			return u
		}
		l := links[n]
		u := reaches(l.at)
		if !u && l.ok {
			if entries == nil {
				entries = slices.Sorted(maps.Keys(tree))
			}
			// What is inside the folder it ends at: sorted, so it is one run.
			from := 0
			if l.to != "" {
				from, _ = slices.BinarySearch(entries, l.to+"/")
			}
			for ; !u && from < len(entries); from++ {
				rel, in := below(entries[from], l.to)
				if !in {
					break
				}
				u = reaches(path.Join(l.at, rel))
			}
		}
		used[n] = u
		return u
	}
	return func(name string) bool { return slices.ContainsFunc(onWay[name], uses) || reaches(name) }
}

// byEntryPath is the manifest by path.
func byEntryPath(es []ManifestEntry) map[string]ManifestEntry {
	m := map[string]ManifestEntry{}
	for _, e := range es {
		m[e.Path] = e
	}
	return m
}

// gitlinksChanged names, sorted, every submodule added, changed or removed: no task may do it.
func gitlinksChanged(a, b []ManifestEntry) []string {
	ma, mb := byEntryPath(a), byEntryPath(b)
	var out []string
	for p := range union(ma, mb) {
		if ea, eb := ma[p], mb[p]; ea != eb && (ea.Mode == ModeGitlink || eb.Mode == ModeGitlink) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxNamed)]
}

// behindLinksChanged reports whether what file leads to by its links, in the reference a, differs in b.
func behindLinksChanged(a, b []ManifestEntry, file string) bool {
	ma, mb := byEntryPath(a), byEntryPath(b)
	guard := guarded(ma, func(p string) bool { return p == file })
	for p := range union(ma, mb) {
		if ma[p] != mb[p] && guard(p) {
			return true
		}
	}
	return false
}
