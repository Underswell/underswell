package toolchain

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Before a build Angular removes every folder of the cache folder but its own version's, so a cache folder that holds
// committed files loses them before the run can see them.

// angularCopy is where the observer's command copies the tree and runs it.
const angularCopy = "/tmp/uw-src"

// angularSpoiled says why the run of project, with the tested target's options, would be misreported or
// would lose committed files; "" is for neither.
func angularSpoiled(file string, workspace []byte, files []string, project string, options map[string]json.RawMessage) string {
	if why := angularReplaced(workspace, project, options); why != "" {
		return why
	}
	return angularPurged(file, workspace, files)
}

// angularPurged says why the cache folder of the workspace in file, or of one of its projects, is refused: a committed
// file of files lies below it. "" is for none.
func angularPurged(file string, workspace []byte, files []string) string {
	top := jsonObject(jsonc(workspace))
	projects := jsonObject(top["projects"])
	holders := []map[string]json.RawMessage{top}
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		holders = append(holders, jsonObject(projects[name]))
	}
	for _, holder := range holders {
		raw, set := jsonObject(jsonObject(holder["cli"])["cache"])["path"]
		if !set {
			continue
		}
		cache := jsonText(raw)
		if !path.IsAbs(cache) {
			cache = path.Join(angularCopy, path.Dir(file), cache)
		}
		below := strings.TrimSuffix(path.Clean(cache), "/") + "/"
		for _, f := range files {
			if strings.HasPrefix(path.Join(angularCopy, f), below) {
				return "cli.cache.path " + strconv.Quote(jsonText(raw)) + " holds the committed file " + strconv.Quote(f) +
					", and Angular removes folders there before the run: set a folder with no committed file"
			}
		}
	}
	return ""
}
