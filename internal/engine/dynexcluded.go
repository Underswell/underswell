package engine

import (
	"context"
	"strconv"

	"underswell/internal/storage"
)

// ExclusionsReader is the read behind Excluded: a project's current exclusions with the id of their revision
// (storage.SettledReader.CurrentExclusions).
type ExclusionsReader interface {
	CurrentExclusions(ctx context.Context, project string) (storage.StoredExclusions, error)
}

// ExcludedFrom is the engine's Excluder over a read of the project's current exclusions: the id of the stored revision (0 when
// none is stored) and its names, from one read, so that the record names the revision the names came from.
func ExcludedFrom(r ExclusionsReader) Excluder { return excludedOf{r} }

type excludedOf struct{ r ExclusionsReader }

func (e excludedOf) Excluded(ctx context.Context, project string) (int64, []string, error) {
	s, err := e.r.CurrentExclusions(ctx, project)
	return s.ID, s.Packages, err
}

// exclusionsRecorded is what the dependency-preparation entry says of the exclusions the task used: the id of the stored revision
// (empty when none is stored), whatever the cache key covers: two revisions that leave the same names share the prepared volume
// and each task's entry names its own revision.
func exclusionsRecorded(revision int64) string {
	if revision == 0 {
		return ""
	}
	return "exclusions-" + strconv.FormatInt(revision, 10)
}
