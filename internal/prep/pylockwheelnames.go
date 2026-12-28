package prep

import (
	"net/url"
	"strings"
)

// wheelNames are the wheel file names of a package table (uv's wheels, poetry's and pdm's files, by file or else by
// the last segment of url, percent-decoded). A source distribution is left out; an entry with no name stays as "", which is unreadable.
func wheelNames(t map[string]any) []string {
	var out []string
	for _, v := range []any{t["files"], t["wheels"]} {
		if v == nil {
			continue
		}
		for _, f := range tables(v) {
			name := str(f["file"])
			if name == "" {
				u, _, _ := strings.Cut(str(f["url"]), "#")
				u, _, _ = strings.Cut(u, "?")
				var err error
				if name, err = url.PathUnescape(u[strings.LastIndex(u, "/")+1:]); err != nil {
					name = ""
				}
			}
			if !strings.HasSuffix(name, ".tar.gz") && !strings.HasSuffix(name, ".zip") && !strings.HasSuffix(name, ".tar.bz2") {
				out = append(out, name)
			}
		}
	}
	return out
}
