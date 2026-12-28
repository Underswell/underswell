package engine

import (
	"context"
	"fmt"
	"slices"

	"underswell/internal/prep"
	"underswell/internal/sourcedriver"
)

// addedData gives the data files a Gradle preparation adds to its build files inputs (prep.GradleAdded), read apart from
// the first read and after it, so that read keeps its files and its groups; data is what it gave. A file over the
// reader's bound for one file, past MaxAddedBytes in all or past the bound on their number is left out and named. Any
// other failed read refuses with the read's reason.
func addedData(ctx context.Context, trees TreeReader, src TreeSource, paths, inputs []string, data map[string][]byte) (map[string][]byte, []string, error) {
	scripts := map[string][]byte{}
	for _, p := range inputs {
		if prep.GradleScript(p) {
			scripts[p] = data[p]
		}
	}
	add, over := prep.GradleAdded(scripts, paths, inputs)
	got, rest := map[string][]byte{}, []string(nil)
	for _, p := range add {
		if raw, ok := data[p]; ok {
			got[p] = raw
		} else {
			rest = append(rest, p)
		}
	}
	for group := range slices.Chunk(rest, prep.AddedPerRead) {
		if err := readAdded(ctx, trees, src, group, got); err != nil {
			return nil, nil, err
		}
	}
	var left []string
	total := 0
	for _, p := range add {
		raw, ok := got[p]
		switch {
		case !ok:
			left = append(left, p+" (larger than 1 MiB)")
		case total+len(raw) > prep.MaxAddedBytes:
			delete(got, p)
			left = append(left, p+" (beyond 8 MiB of data files)")
		default:
			total += len(raw)
		}
	}
	for _, p := range over {
		left = append(left, p+" (beyond 64 data files)")
	}
	return got, left, nil
}

// readAdded reads group into got. A group the reader finds too large is read file by file, and a file it finds too large
// alone stays out of got.
func readAdded(ctx context.Context, trees TreeReader, src TreeSource, group []string, got map[string][]byte) error {
	data, err := trees.Read(ctx, src, group)
	if refusal := soleRefusal(err); refusal != nil && refusal.Code == sourcedriver.CodeTreeTooLarge {
		if len(group) == 1 {
			return nil
		}
		for i := range group {
			if err := readAdded(ctx, trees, src, group[i:i+1], got); err != nil {
				return err
			}
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("engine: reading the data files of %s: %w", src.Base, err)
	}
	for _, p := range group {
		raw, ok := data[p]
		if !ok {
			return fmt.Errorf("engine: the tree reader gave no content for %s", p)
		}
		got[p] = raw
	}
	return nil
}
