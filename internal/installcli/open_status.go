package installcli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"

	"underswell/internal/openimage"
)

// openProjects says, for status with no active project, each open project that has an image or a job of its own, by the
// same look as "project status". What could not be asked is said: it is never taken for none.
func openProjects(ctx context.Context, env Env) (lines []string) {
	entries, err := os.ReadDir(openRecordDir(env))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return []string{"project: not known: " + err.Error()}
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		rec, _, err := loadOpenRecord(env, name)
		if err == nil && rec.Project != nil && rec.Project.Open == "" { // a closed project of that name
			continue
		}
		var state string
		var had []openimage.Image
		if err == nil {
			state, _, err = openJobState(ctx, env, openJobName(env, name))
		}
		if err == nil {
			had, err = openImagesOf(ctx, env, name)
		}
		said := "project: " + name + ", open; "
		switch {
		case err != nil:
			said += "what there is of it could not be read: " + err.Error()
		case strings.HasPrefix(state, "running "):
			said += "its job is running; next: underswell project status " + name
		case state != "":
			said += "its job ended (" + state + "); what it said: underswell project status " + name + "; to go on: underswell project open " + name
		case len(had) > 0:
			said += "no job of it runs; to get it running: underswell project open " + name
		default: // only the name is recorded
			continue
		}
		lines = append(lines, said)
	}
	return lines
}
