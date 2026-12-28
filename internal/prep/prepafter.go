package prep

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"underswell/internal/sandbox"
)

// RecipeFailure is the whole diagnostic of a preparation whose recipe exited with a nonzero code: the recipe's version, the exit code and,
// when the deps proxy denied hosts, the note that names them (DeniedNote). It is the one place that writes it, and what a caller compares
// a preparation's error with to know that the preparation ended so and in no other way.
func RecipeFailure(version string, exit int, denied map[string]int) string {
	return strings.TrimSuffix("prep: the recipe "+version+" exited "+strconv.Itoa(exit)+"; "+DeniedNote(denied), "; ")
}

// after reads what a preparation left in o: the deps proxy's decisions, then, when the recipe succeeded, the finished
// cache's entries and both digests. A recipe that failed is a failure naming its exit code and the denied hosts.
func (r Run) after(ctx context.Context, d sandbox.Docker, vol string, o *Outcome) error {
	logs, err := d.Run(ctx, nil, "logs", r.proxy())
	if err == nil {
		o.Denied, err = Denied([]byte(logs.Stdout))
	}
	switch {
	case err != nil:
		return errors.New("prep: the deps proxy's decisions: " + err.Error())
	case o.Exit != 0:
		return errors.New(RecipeFailure(r.Recipe.Version, o.Exit, o.Denied))
	}
	o.Entries, o.Size, err = list(ctx, d, r.listArgs(vol))
	if err == nil {
		err = r.checkExcluded(o.Entries)
	}
	if err == nil {
		o.Content, err = ContentDigest(o.Entries)
	}
	if err == nil {
		o.Artifact, err = ArtifactDigest(o.Entries)
	}
	return err
}
